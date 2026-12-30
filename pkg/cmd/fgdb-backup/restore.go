// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package main

import (
	"bufio"
	"compress/gzip"
	"context"
	cryptorand "crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// RestoreOptions is the restore command.
type RestoreOptions struct {
	URL            string
	Src            string
	Location       Location
	Databases      []string
	Force          bool
	InPlace        bool
	Load           string
	ImportListen   string
	ServeAddr      string
	ServeAdvertise string
	ServeTLSCert   string
	ServeTLSKey    string
	JSON           bool
	Plan           bool
	PlanFormat     string
	SwapRestore    bool
	Retention      int
	TestingMode    bool
	ConfigPath     string
}

// Problem is one object that could not be restored. These are never skipped silently.
type Problem struct {
	Object string `json:"object"`
	Kind   string `json:"kind"`
	SQL    string `json:"sql,omitempty"`
	Error  string `json:"error"`
}

// RestoreResult is the machine-readable restore summary.
type RestoreResult struct {
	OK            bool         `json:"ok"`
	Error         string       `json:"error,omitempty"`
	Backup        string       `json:"backup,omitempty"`
	AsOf          string       `json:"as_of,omitempty"`
	SourceVersion string       `json:"source_version,omitempty"`
	Tables        int          `json:"tables,omitempty"`
	Rows          int64        `json:"rows,omitempty"`
	Incompatible  []Problem    `json:"incompatible,omitempty"`
	Warnings      []string     `json:"warnings,omitempty"`
	Plan          *RestorePlan `json:"plan,omitempty"`
}

// RestorePlan is read-only information gathered before a restore can mutate
// a cluster. It is also returned by --plan for scripting and review.
type RestorePlan struct {
	OK      bool     `json:"ok"`
	Drop    []string `json:"drop,omitempty"`
	Checks  []string `json:"checks,omitempty"`
	Reasons []string `json:"reasons,omitempty"`
	Swap    []string `json:"swap,omitempty"`
}

type planRefusalError struct {
	message string
}

func (e *planRefusalError) Error() string { return e.message }

// errCopyLoadRefused is returned before restore opens the backup or connects
// to the target. The COPY loader stays in the tree until it is repaired, but
// no command line reaches it.
var errCopyLoadRefused = errors.New("--load=copy is refused because it does not restore data correctly: " +
	"BYTES values are stored as their literal escaped text, STRING COLLATE columns are not restored correctly, " +
	"and --force=in-place with --load=copy fails with SQLSTATE 25P02. " +
	"Use --load=import, the default and the supported loader. Nothing was changed")

type restoreBundle struct {
	root     Location
	store    Store
	base     string
	manifest Manifest
	objects  ObjectsFile
}

func runRestore(ctx context.Context, opt RestoreOptions) (RestoreResult, error) {
	var res RestoreResult
	opt, err := normalizeRestoreOptions(opt)
	if err != nil {
		return res, err
	}
	bundle, err := openRestoreBundle(ctx, opt)
	if err != nil {
		return res, err
	}
	res.Backup = bundle.root.String() + "/" + bundle.base
	res.AsOf = bundle.manifest.AsOf
	res.SourceVersion = bundle.manifest.SourceVersion

	selected, err := selectDatabases(bundle.manifest, opt.Databases)
	if err != nil {
		return res, err
	}
	res.Warnings = oldArrayCastWarnings(bundle.manifest, selected)
	for _, w := range res.Warnings {
		logf("warning: %s", w)
	}
	db, err := connect(ctx, opt.URL)
	if err != nil {
		return res, err
	}
	defer db.Close(ctx)

	plan, err := buildRestorePlan(ctx, restorePlanOptions{
		db: db, objects: bundle.objects, manifest: bundle.manifest,
		selected: selected, force: opt.Force, inPlace: opt.InPlace,
		swapDefault: opt.SwapRestore,
	})
	if err != nil {
		return res, err
	}
	res.Plan = &plan
	if opt.Plan {
		// The database plan is read-only. The listener check binds and closes
		// a socket when a served import needs one, and it does not start the
		// file server or change the cluster.
		if err := reviewImportListener(&plan, bundle.store, opt); err != nil {
			return res, err
		}
		if opt.PlanFormat == "text" {
			printRestorePlan(plan)
		}
		if !plan.OK {
			return res, &planRefusalError{message: "restore preflight refused: " + strings.Join(plan.Reasons, "; ")}
		}
		res.OK = true
		return res, nil
	}
	if !plan.OK {
		return res, fmt.Errorf("restore preflight refused: %s", strings.Join(plan.Reasons, "; "))
	}
	// Swap restores into a new database and renames only after the load
	// succeeds, so a late listener failure still leaves the original in place.
	// That path keeps its own listen timing.
	if len(plan.Swap) > 0 && !opt.InPlace {
		return restoreAsideAndSwap(ctx, db, bundle, selected, opt, res, plan)
	}
	return restoreKeepingListener(ctx, db, bundle, selected, opt, res)
}

// restoreKeepingListener is the path that can drop existing objects before IMPORT.
// IMPORT cannot share the drop transaction used by --load=copy, so a listener
// opened only at load time can refuse after that drop has committed. The
// listener is opened, checked, and held here, and the same socket is used for
// the load.
func restoreKeepingListener(ctx context.Context, db *database, bundle restoreBundle, selected map[string]bool, opt RestoreOptions, res RestoreResult) (out RestoreResult, err error) {
	out = res
	var hold listenerHold
	if servedImport(bundle.store, opt) {
		hold.ln, err = listenImport(opt)
		if err != nil {
			return out, err
		}
	}
	defer func() {
		if cerr := hold.close(); cerr != nil {
			err = joinCloseErr(err, "close import listener", cerr)
		}
	}()
	restore := func(ctx context.Context) error {
		if err := guardRestoreTargets(ctx, db, bundle.objects, selected, opt.Force && opt.InPlace, opt.InPlace && opt.Load == "copy"); err != nil {
			return err
		}
		if stopped, err := restoreSchema(ctx, db, bundle.objects, selected, &out); stopped {
			return err
		}
		if err := prepareTargets(ctx, db, bundle.manifest, selected); err != nil {
			return err
		}
		warnings, err := loadSelected(ctx, db, bundle, selected, opt, hold.take())
		if err != nil {
			return err
		}
		out.Warnings = append(out.Warnings, warnings...)
		var finishErr error
		out, finishErr = finishRestore(ctx, db, bundle, selected, &out)
		return finishErr
	}
	if opt.InPlace && opt.Load == "copy" {
		err = db.withTransaction(ctx, restore)
	} else {
		err = restore(ctx)
	}
	return out, err
}

type restorePlanOptions struct {
	db          *database
	objects     ObjectsFile
	manifest    Manifest
	selected    map[string]bool
	force       bool
	inPlace     bool
	swapDefault bool
}

func buildRestorePlan(ctx context.Context, opt restorePlanOptions) (RestorePlan, error) {
	plan := RestorePlan{OK: true}
	plan.Checks = append(plan.Checks, "backup checksums and manifest")
	plan.Checks = append(plan.Checks, "target database permissions")
	for _, database := range opt.objects.Databases {
		if !opt.selected[database.Name] {
			continue
		}
		result, err := planDatabase(ctx, opt.db, opt.objects, database.Name, opt.force, opt.inPlace, opt.swapDefault)
		if err != nil {
			return plan, err
		}
		plan.Reasons = append(plan.Reasons, result.reasons...)
		plan.Checks = append(plan.Checks, result.checks...)
		if result.swap != "" {
			plan.Swap = append(plan.Swap, result.swap)
		}
	}
	plan.OK = len(plan.Reasons) == 0
	for _, st := range opt.objects.Statements {
		if opt.selected[st.Database] && droppableKind(st.Kind) {
			plan.Drop = append(plan.Drop, st.Kind+" "+st.Object)
		}
	}
	return plan, nil
}

type databasePlan struct {
	reasons []string
	checks  []string
	swap    string
}

func planDatabase(ctx context.Context, db *database, objects ObjectsFile, name string, force, inPlace, swapDefault bool) (databasePlan, error) {
	var result databasePlan
	exists, err := databaseExists(ctx, db, name)
	if err != nil {
		return result, err
	}
	if !exists {
		result.checks = append(result.checks, "database "+name+" will be created")
		return result, nil
	}
	hasObjects, err := databaseHasUserObjects(ctx, db, name)
	if err != nil {
		return result, err
	}
	if !hasObjects {
		return result, nil
	}
	if !force {
		result.reasons = append(result.reasons, fmt.Sprintf("database %s is not empty; plain restore never replaces an existing database; use --force after reviewing this plan", name))
		return result, nil
	}
	if inPlace || !swapDefault {
		if !inPlace {
			result.reasons = append(result.reasons, fmt.Sprintf("database %s cannot use swap because it is disabled; rerun with --force=in-place", name))
			return result, nil
		}
		return result, nil
	}
	if err := db.use(ctx, name); err != nil {
		return result, err
	}
	result.reasons = dependencyReasons(ctx, db, objects, name)
	result.reasons = append(result.reasons, restoredDependencyReasons(objects, name)...)
	if len(result.reasons) > 0 {
		return result, nil
	}
	if err := databaseRenameBlocked(ctx, db, name); err != nil {
		result.reasons = append(result.reasons, err.Error())
		return result, nil
	}
	temp, _, err := swapNames(ctx, db, name)
	if err != nil {
		result.reasons = append(result.reasons, err.Error())
		return result, nil
	}
	result.swap = name
	result.checks = append(result.checks, fmt.Sprintf("database %s can be restored beside the existing copy as %s", name, temp))
	return result, nil
}

func databaseRenameBlocked(ctx context.Context, db *database, name string) error {
	rels, err := listRelations(ctx, db)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if rel.Type == "view" || rel.Type == "materialized view" {
			return fmt.Errorf("database %s cannot be renamed safely while %s.%s is present", name, rel.Schema, rel.Name)
		}
	}
	if err := routinesBlockRename(ctx, db, name); err != nil {
		return err
	}
	databases, err := listDatabases(ctx, db, nil)
	if err != nil {
		return err
	}
	for _, other := range databases {
		if other == name || skippedDatabase(other) {
			continue
		}
		if err := db.use(ctx, other); err != nil {
			return err
		}
		if err := externalDatabaseDependencies(ctx, db, name, other); err != nil {
			return err
		}
	}
	if err := db.use(ctx, name); err != nil {
		return err
	}
	return nil
}

func routinesBlockRename(ctx context.Context, db *database, name string) error {
	for _, table := range []string{"create_function_statements", "create_procedure_statements"} {
		rows, err := db.query(ctx, "SELECT schema_name, "+strings.TrimSuffix(strings.TrimPrefix(table, "create_"), "_statements")+"_name FROM crdb_internal."+table)
		if err != nil {
			return fmt.Errorf("inspect routines in %s: %w", name, err)
		}
		for rows.Next() {
			var schema, routine string
			if err := rows.Scan(&schema, &routine); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			return fmt.Errorf("database %s cannot be renamed safely while %s.%s is present", name, schema, routine)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	return nil
}

func externalDatabaseDependencies(ctx context.Context, db *database, target, database string) error {
	if err := externalRelationDependencies(ctx, db, target, database); err != nil {
		return err
	}
	return externalRoutineDependencies(ctx, db, target, database)
}

func externalRelationDependencies(ctx context.Context, db *database, target, database string) error {
	rels, err := listRelations(ctx, db)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if rel.Type != "view" && rel.Type != "materialized view" {
			continue
		}
		create, err := showCreateRelation(ctx, db, rel)
		if err != nil {
			return err
		}
		if containsDatabaseReference(create, target) {
			return fmt.Errorf("database %s cannot be renamed: %s.%s in database %s depends on it", target, rel.Schema, rel.Name, database)
		}
	}
	return nil
}

func externalRoutineDependencies(ctx context.Context, db *database, target, database string) error {
	for _, routine := range []string{"function", "procedure"} {
		rows, err := db.query(ctx, "SELECT schema_name, "+routine+"_name, create_statement FROM crdb_internal.create_"+routine+"_statements")
		if err != nil {
			return err
		}
		for rows.Next() {
			var schema, name, create string
			if err := rows.Scan(&schema, &name, &create); err != nil {
				rows.Close()
				return err
			}
			if containsDatabaseReference(create, target) {
				rows.Close()
				return fmt.Errorf("database %s cannot be renamed: %s.%s in database %s depends on it", target, schema, name, database)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	return nil
}

func containsDatabaseReference(sql, database string) bool {
	lower := strings.ToLower(sql)
	return strings.Contains(lower, strings.ToLower(database)+".") ||
		strings.Contains(lower, `"`+strings.ToLower(database)+`".`)
}

func restoredDependencyReasons(objects ObjectsFile, database string) []string {
	var reasons []string
	for _, st := range objects.Statements {
		if st.Database != database {
			continue
		}
		switch st.Kind {
		case "view", "materialized_view", "function", "procedure":
			reasons = append(reasons, fmt.Sprintf("restored %s %s may block database rename", st.Kind, st.Object))
		}
	}
	return reasons
}

func dependencyReasons(ctx context.Context, db *database, objects ObjectsFile, name string) []string {
	var reasons []string
	if err := outsideForeignKeys(ctx, db, objects, name); err != nil {
		reasons = append(reasons, err.Error())
	}
	if err := outsideCatalogDependencies(ctx, db, objects, name); err != nil {
		reasons = append(reasons, err.Error())
	}
	return reasons
}

func droppableKind(kind string) bool {
	switch kind {
	case "view", "materialized_view", "function", "procedure", "table", "sequence", "type":
		return true
	default:
		return false
	}
}

func printRestorePlan(plan RestorePlan) {
	fmt.Printf("restore plan: %s\n", map[bool]string{true: "OK", false: "REFUSE"}[plan.OK])
	for _, check := range plan.Checks {
		fmt.Printf("check: %s\n", check)
	}
	if len(plan.Swap) == 0 {
		for _, object := range plan.Drop {
			fmt.Printf("drop: %s\n", object)
		}
	}
	for _, database := range plan.Swap {
		fmt.Printf("swap: %s\n", database)
	}
	for _, reason := range plan.Reasons {
		fmt.Printf("reason: %s\n", reason)
	}
	fmt.Println("plan only; nothing changed")
}

func normalizeRestoreOptions(opt RestoreOptions) (RestoreOptions, error) {
	if opt.Load == "" {
		opt.Load = "import"
	}
	if opt.Load == "copy" {
		return opt, errCopyLoadRefused
	}
	if opt.Load != "import" {
		return opt, fmt.Errorf("--load must be import")
	}
	if opt.ImportListen == "" {
		opt.ImportListen = defaultImportListen
	}
	if err := checkServeTLS(opt.ServeTLSCert, opt.ServeTLSKey); err != nil {
		return opt, err
	}
	return opt, nil
}

func checkServeTLS(cert, key string) error {
	if (cert == "") == (key == "") {
		return nil
	}
	return fmt.Errorf("HTTPS for the import file server needs both --%s and --%s", flagServeTLSCert, flagServeTLSKey)
}

func openRestoreBundle(ctx context.Context, opt RestoreOptions) (restoreBundle, error) {
	var bundle restoreBundle
	root, rel, err := resolveBackup(ctx, opt.Location, opt.Src)
	if err != nil {
		return bundle, err
	}
	store, base, err := openBackup(ctx, root, rel)
	if err != nil {
		return bundle, err
	}
	manifest, err := readManifest(ctx, store, base)
	if err != nil {
		return bundle, err
	}
	// Check every checksum before trusting objects.json. Table files are
	// verified in manifest order, which is the order IMPORT reads them.
	if _, _, err := verifyBackup(ctx, store, base, manifest); err != nil {
		return bundle, err
	}
	objects, err := readObjects(ctx, store, base, manifest)
	if err != nil {
		return bundle, err
	}
	bundle.root = root
	bundle.store = store
	bundle.base = base
	bundle.manifest = manifest
	bundle.objects = objects
	return bundle, nil
}

func selectDatabases(manifest Manifest, only []string) (map[string]bool, error) {
	selected := map[string]bool{}
	if len(only) == 0 {
		for _, d := range manifest.Databases {
			selected[d] = true
		}
		return selected, nil
	}
	have := map[string]bool{}
	for _, d := range manifest.Databases {
		have[d] = true
	}
	for _, d := range only {
		if !have[d] {
			return nil, fmt.Errorf("backup does not contain database %q", d)
		}
		selected[d] = true
	}
	return selected, nil
}

func restoreSchema(ctx context.Context, db *database, objects ObjectsFile, selected map[string]bool, res *RestoreResult) (bool, error) {
	problems := createSelectedDatabases(ctx, db, objects.Databases, selected)
	if len(problems) > 0 {
		return stopIncompatible(res, problems)
	}
	// Views, plain and materialized, are created after the row load. A plain
	// view can read a materialized view, and a materialized view needs the
	// table rows to be present when it is created.
	pre := []string{"schema", "type", "sequence", "table", "index", "function", "procedure", "other"}
	problems = applyStatements(ctx, db, objects.Statements, selected, pre, true)
	if len(problems) > 0 {
		return stopIncompatible(res, problems)
	}
	return false, nil
}

func stopIncompatible(res *RestoreResult, problems []Problem) (bool, error) {
	res.Incompatible = problems
	return true, incompatibleError(problems)
}

func createSelectedDatabases(ctx context.Context, db *database, databases []NamedSQL, selected map[string]bool) []Problem {
	var problems []Problem
	for _, database := range databases {
		if !selected[database.Name] {
			continue
		}
		if p, ok := createDatabase(ctx, db, database); !ok {
			problems = append(problems, p)
		} else if err := waitForDatabase(ctx, db, database.Name); err != nil {
			problems = append(problems, Problem{Object: database.Name, Kind: "database", Error: err.Error()})
		}
	}
	return problems
}

func waitForDatabase(ctx context.Context, db *database, name string) error {
	for attempt := 0; attempt < 20; attempt++ {
		exists, err := databaseExists(ctx, db, name)
		if err != nil {
			return err
		}
		if exists {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("database %s was not visible after CREATE DATABASE", name)
}

func createDatabase(ctx context.Context, db *database, database NamedSQL) (Problem, bool) {
	if _, err := db.exec(ctx, database.SQL); err != nil && !isDuplicate(err) {
		return Problem{Object: database.Name, Kind: "database", SQL: database.SQL, Error: err.Error()}, false
	}
	return Problem{}, true
}

func applyStatements(ctx context.Context, db *database, stmts []Statement, selected map[string]bool, kinds []string, ignoreDup bool) []Problem {
	var problems []Problem
	for _, kind := range kinds {
		problems = append(problems, applyKind(ctx, db, stmts, selected, kind, ignoreDup)...)
	}
	return problems
}

// applyKindsInOrder runs every matching statement in the order it was
// backed up. applyStatements groups by kind, which would create every plain
// view before any materialized view.
func applyKindsInOrder(ctx context.Context, db *database, stmts []Statement, selected map[string]bool, kinds []string, ignoreDup bool) []Problem {
	want := map[string]bool{}
	for _, kind := range kinds {
		want[kind] = true
	}
	var problems []Problem
	for _, st := range stmts {
		if !want[st.Kind] || !selected[st.Database] {
			continue
		}
		if p, ok := execStatement(ctx, db, st, ignoreDup); !ok {
			problems = append(problems, p)
		}
	}
	return problems
}

func applyKind(ctx context.Context, db *database, stmts []Statement, selected map[string]bool, kind string, ignoreDup bool) []Problem {
	var problems []Problem
	for _, st := range stmts {
		if st.Kind != kind || !selected[st.Database] {
			continue
		}
		if p, ok := execStatement(ctx, db, st, ignoreDup); !ok {
			problems = append(problems, p)
		}
	}
	return problems
}

func execStatement(ctx context.Context, db *database, st Statement, ignoreDup bool) (Problem, bool) {
	if err := db.use(ctx, st.Database); err != nil {
		return Problem{Object: st.Database, Kind: "database", Error: err.Error()}, false
	}
	if err := runStatement(ctx, db, st.SQL, ignoreDup); err != nil {
		return Problem{Object: statementObject(st), Kind: st.Kind, SQL: st.SQL, Error: err.Error()}, false
	}
	return Problem{}, true
}

func runStatement(ctx context.Context, db *database, sql string, ignoreDup bool) error {
	_, err := db.exec(ctx, sql)
	if err != nil && ignoreDup && isDuplicate(err) {
		return nil
	}
	return err
}

func statementObject(st Statement) string {
	if st.Object == "" {
		return st.Kind
	}
	return st.Object
}

func prepareTargets(ctx context.Context, db *database, manifest Manifest, selected map[string]bool) error {
	nonEmpty, err := nonEmptyTables(ctx, db, manifest, selected)
	if err != nil {
		return err
	}
	if len(nonEmpty) > 0 {
		return fmt.Errorf("target tables still have rows after preparing the restore (%s). Rerun with --force to drop and recreate the objects in the backup. This does not empty unrelated tables", strings.Join(nonEmpty, ", "))
	}
	return nil
}

func nonEmptyTables(ctx context.Context, db *database, manifest Manifest, selected map[string]bool) ([]string, error) {
	var nonEmpty []string
	for _, table := range manifest.Tables {
		if !selected[table.Database] {
			continue
		}
		empty, err := tableIsEmpty(ctx, db, table)
		if err != nil {
			return nil, err
		}
		if !empty {
			nonEmpty = append(nonEmpty, table.qualified())
		}
	}
	return nonEmpty, nil
}

func loadSelected(ctx context.Context, db *database, bundle restoreBundle, selected map[string]bool, opt RestoreOptions, ln net.Listener) ([]string, error) {
	if opt.Load == "copy" {
		if err := closeListener(ln, nil); err != nil {
			return nil, err
		}
		return loadCopy(ctx, db, bundle.store, bundle.base, bundle.manifest, selected)
	}
	return loadImport(ctx, importRequest{
		db: db, store: bundle.store, root: bundle.root, base: bundle.base,
		manifest: bundle.manifest, selected: selected, opt: opt, listener: ln,
	})
}

func finishRestore(ctx context.Context, db *database, bundle restoreBundle, selected map[string]bool, res *RestoreResult) (RestoreResult, error) {
	problems := applyKindsInOrder(ctx, db, bundle.objects.Statements, selected, []string{"view", "materialized_view"}, false)
	problems = append(problems, applyStatements(ctx, db, bundle.objects.Statements, selected, []string{"foreign_key", "alter"}, false)...)
	problems = append(problems, restoreSequences(ctx, db, bundle.objects.SequenceValues, selected)...)
	res.Warnings = append(res.Warnings, restoreGrants(ctx, db, bundle.objects.Grants)...)
	res.Warnings = append(res.Warnings, restoreZones(ctx, db, bundle.objects.Zones, selected, bundle.manifest)...)
	rows, tables, countProblems := checkRestoredRows(ctx, db, bundle.manifest, selected)
	problems = append(problems, countProblems...)
	res.Rows = rows
	res.Tables = tables
	res.Incompatible = problems
	if len(problems) > 0 {
		res.OK = false
		return *res, incompatibleError(problems)
	}
	res.OK = true
	return *res, nil
}

func restoreSequences(ctx context.Context, db *database, seqs []SequenceValue, selected map[string]bool) []Problem {
	var problems []Problem
	for _, seq := range seqs {
		if !selected[seq.Database] {
			continue
		}
		if p, ok := restoreSequence(ctx, db, seq); !ok {
			problems = append(problems, p)
		}
	}
	return problems
}

func restoreSequence(ctx context.Context, db *database, seq SequenceValue) (Problem, bool) {
	if err := db.use(ctx, seq.Database); err != nil {
		return Problem{Object: seq.Object, Kind: "sequence_value", SQL: seq.SQL, Error: err.Error()}, false
	}
	if _, err := db.exec(ctx, seq.SQL); err != nil {
		return Problem{Object: seq.Object, Kind: "sequence_value", SQL: seq.SQL, Error: err.Error()}, false
	}
	return Problem{}, true
}

func restoreGrants(ctx context.Context, db *database, grants []string) []string {
	var warnings []string
	for _, g := range grants {
		if _, err := db.exec(ctx, g); err != nil && !isDuplicate(err) {
			warnings = append(warnings, "grant skipped: "+oneLine(err.Error())+" sql: "+oneLine(g))
		}
	}
	return warnings
}

func restoreZones(ctx context.Context, db *database, zones []ZoneStatement, selected map[string]bool, manifest Manifest) []string {
	var warnings []string
	for _, z := range zones {
		if warning, ok := restoreZone(ctx, db, z, selected, manifest); ok {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

func restoreZone(ctx context.Context, db *database, z ZoneStatement, selected map[string]bool, manifest Manifest) (string, bool) {
	if z.SQL == "" || !zoneInScope(z, selected, manifest) {
		return "", false
	}
	if _, err := db.exec(ctx, z.SQL); err != nil {
		return fmt.Sprintf("zone config skipped for %s: %s", z.Object, oneLine(err.Error())), true
	}
	return "", false
}

func checkRestoredRows(ctx context.Context, db *database, manifest Manifest, selected map[string]bool) (int64, int, []Problem) {
	var rows int64
	var tables int
	var problems []Problem
	for _, table := range manifest.Tables {
		if !selected[table.Database] {
			continue
		}
		n, problem, ok := countRestoredTable(ctx, db, table)
		if !ok {
			problems = append(problems, problem)
			continue
		}
		rows += n
		tables++
	}
	return rows, tables, problems
}

func countRestoredTable(ctx context.Context, db *database, table TableEntry) (int64, Problem, bool) {
	var n int64
	q := "SELECT count(*) FROM " + qualified(table.Database, table.Schema, table.Name)
	if err := db.queryRow(ctx, q).Scan(&n); err != nil {
		return 0, Problem{Object: table.qualified(), Kind: "row_count", Error: err.Error()}, false
	}
	if n != table.RowCount {
		return 0, Problem{
			Object: table.qualified(),
			Kind:   "row_count",
			Error:  fmt.Sprintf("target has %d rows, backup has %d", n, table.RowCount),
		}, false
	}
	return n, Problem{}, true
}

func zoneInScope(z ZoneStatement, selected map[string]bool, manifest Manifest) bool {
	if z.Database != "" {
		return selected[z.Database]
	}
	for _, d := range manifest.Databases {
		if selected[d] && zoneObjectNames(z.Object, d) {
			return true
		}
	}
	return false
}

func tableIsEmpty(ctx context.Context, db *database, table TableEntry) (bool, error) {
	var n int
	q := "SELECT 1 FROM " + qualified(table.Database, table.Schema, table.Name) + " LIMIT 1"
	err := db.queryRow(ctx, q).Scan(&n)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, nil
		}
		return false, fmt.Errorf("check %s: %w", table.qualified(), err)
	}
	return false, nil
}

// importRequest is one IMPORT INTO pass over a backup.
type importRequest struct {
	db       *database
	store    Store
	root     Location
	base     string
	manifest Manifest
	selected map[string]bool
	opt      RestoreOptions
	listener net.Listener
}

func loadImport(ctx context.Context, req importRequest) (warnings []string, err error) {
	if req.opt.TestingMode {
		if err = testingImportProbe(ctx, req.db); err != nil {
			return nil, closeListener(req.listener, err)
		}
	}
	httpBase, closer, serveErr, err := serveLocalBackup(req)
	if err != nil {
		return nil, err
	}
	if closer != nil {
		defer func() {
			if cerr := closer(); cerr != nil {
				err = joinCloseErr(err, "close import file server", cerr)
			}
		}()
	}
	if err = serveFailure(serveErr); err != nil {
		return nil, err
	}
	for _, table := range req.manifest.Tables {
		if err = importLoadedTable(ctx, req, httpBase, serveErr, table); err != nil {
			return warnings, err
		}
	}
	if err = serveFailure(serveErr); err != nil {
		return warnings, err
	}
	return warnings, nil
}

func importLoadedTable(ctx context.Context, req importRequest, httpBase string, serveErr <-chan error, table TableEntry) error {
	if err := serveFailure(serveErr); err != nil {
		return err
	}
	err := importTable(ctx, req, httpBase, table)
	if err == nil {
		return nil
	}
	if startErr := serveFailure(serveErr); startErr != nil {
		return startErr
	}
	return err
}

func serveFailure(errs <-chan error) error {
	err := takeServeError(errs)
	if err == nil {
		return nil
	}
	return fmt.Errorf("import file server: %w", err)
}

func takeServeError(errs <-chan error) error {
	if errs == nil {
		return nil
	}
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}

func testingImportProbe(ctx context.Context, db *database) error {
	name := "__fgdb_backup_probe_" + strings.ToLower(strings.ReplaceAll(newBackupID(time.Now()), ".", ""))
	if _, err := db.exec(ctx, "CREATE TABLE "+quoteIdent(name)+" (value STRING)"); err != nil {
		return fmt.Errorf("testing-mode scratch import setup: %w", err)
	}
	cleanup := func() {
		_, _ = db.exec(context.Background(), "DROP TABLE IF EXISTS "+quoteIdent(name))
	}
	if err := db.copyFrom(ctx, strings.NewReader("probe\n"), "COPY "+quoteIdent(name)+" (value) FROM STDIN"); err != nil {
		cleanup()
		return fmt.Errorf("testing-mode scratch import: %w", err)
	}
	cleanup()
	return nil
}

func serveLocalBackup(req importRequest) (string, func() error, <-chan error, error) {
	if s3s, ok := req.store.(*s3Store); ok && s3s.implicitImport() {
		if err := closeListener(req.listener, nil); err != nil {
			return "", nil, nil, err
		}
		return "", nil, nil, nil
	}
	ln := req.listener
	if ln == nil {
		var err error
		ln, err = listenImport(req.opt)
		if err != nil {
			return "", nil, nil, err
		}
	}
	token, err := serveToken()
	if err != nil {
		return "", nil, nil, closeListener(ln, err)
	}
	return startImportServer(ln, token, req)
}

// reviewImportListener records whether this restore would serve files.
// A served import is bound and then closed so --plan can report the same
// wildcard, TLS, and bind result as a real restore without leaving a server
// running. COPY and implicit S3 do not bind.
func reviewImportListener(plan *RestorePlan, store Store, opt RestoreOptions) error {
	if !servedImport(store, opt) {
		plan.Checks = append(plan.Checks, "import file server not required")
		return nil
	}
	ln, err := listenImport(opt)
	if err != nil {
		plan.Reasons = append(plan.Reasons, err.Error())
		plan.OK = false
		return nil
	}
	bound := ln.Addr().String()
	if cerr := ln.Close(); cerr != nil {
		return fmt.Errorf("close import listener: %w", cerr)
	}
	plan.Checks = append(plan.Checks, "import listener "+bound)
	return nil
}

// servedImport reports whether load will start the local import file server.
// Implicit S3 is read by the database node, and COPY streams over the SQL
// connection, so neither needs a listener.
func servedImport(store Store, opt RestoreOptions) bool {
	if opt.Load == "copy" {
		return false
	}
	if s3s, ok := store.(*s3Store); ok && s3s.implicitImport() {
		return false
	}
	return true
}

// listenerHold keeps the socket acquired before a destructive restore until
// the load takes ownership of it.
type listenerHold struct {
	ln net.Listener
}

func (h *listenerHold) take() net.Listener {
	ln := h.ln
	h.ln = nil
	return ln
}

func (h *listenerHold) close() error {
	if h.ln == nil {
		return nil
	}
	err := h.ln.Close()
	h.ln = nil
	return err
}

func closeListener(ln net.Listener, err error) error {
	if ln == nil {
		return err
	}
	return joinCloseErr(err, "close import listener", ln.Close())
}

func joinCloseErr(err error, what string, cerr error) error {
	if cerr == nil {
		return err
	}
	if err == nil {
		return fmt.Errorf("%s: %w", what, cerr)
	}
	return fmt.Errorf("%w; %s: %v", err, what, cerr)
}

// listenTCP opens the import file server socket. Tests replace it so a
// hostname can resolve to an unspecified address without a DNS lookup.
var listenTCP = net.Listen

func listenImport(opt RestoreOptions) (net.Listener, error) {
	addr := bindAddress(opt)
	if err := refuseWildcardBind(addr, opt.ServeAdvertise); err != nil {
		return nil, err
	}
	ln, err := listenTCP("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen for IMPORT: %w", err)
	}
	if err := refuseListenedWildcard(ln, addr, opt.ServeAdvertise); err != nil {
		return nil, closeListener(ln, err)
	}
	wrapped, err := maybeTLSListener(ln, opt)
	if err != nil {
		return nil, closeListener(ln, err)
	}
	return wrapped, nil
}

func bindAddress(opt RestoreOptions) string {
	if opt.ServeAddr != "" {
		return opt.ServeAddr
	}
	if opt.ImportListen != "" {
		return opt.ImportListen
	}
	return defaultImportListen
}

func refuseWildcardBind(addr, advertise string) error {
	if advertise != "" || !wildcardHost(bindHost(addr)) {
		return nil
	}
	return wildcardBindError(addr)
}

func refuseListenedWildcard(ln net.Listener, addr, advertise string) error {
	if advertise != "" || !listenedUnspecified(ln) {
		return nil
	}
	return wildcardBindError(addr)
}

func listenedUnspecified(ln net.Listener) bool {
	tcp, ok := ln.Addr().(*net.TCPAddr)
	return ok && tcp != nil && tcp.IP.IsUnspecified()
}

func wildcardBindError(addr string) error {
	return fmt.Errorf("refusing to bind %s; pass --%s with an address the database nodes can reach", addr, flagServeAdvertise)
}

func bindHost(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return strings.Trim(addr, "[]")
	}
	return host
}

// wildcardHost reports whether host is an unspecified bind. An empty host is
// the :port form, which net.Listen treats as every interface. The host "0"
// is the same bind written as 0:port. Zoned forms such as ::%lo are included
// because ParseIP rejects the zone.
func wildcardHost(host string) bool {
	if host == "" || host == "0" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsUnspecified()
	}
	return zonedUnspecified(host)
}

func zonedUnspecified(host string) bool {
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return net.IP(addr.WithZone("").AsSlice()).IsUnspecified()
}

func maybeTLSListener(ln net.Listener, opt RestoreOptions) (net.Listener, error) {
	if opt.ServeTLSCert == "" && opt.ServeTLSKey == "" {
		return ln, nil
	}
	if err := checkServeTLS(opt.ServeTLSCert, opt.ServeTLSKey); err != nil {
		return nil, err
	}
	cert, err := tls.LoadX509KeyPair(opt.ServeTLSCert, opt.ServeTLSKey)
	if err != nil {
		return nil, fmt.Errorf("import file server TLS: %w", err)
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	return tls.NewListener(ln, cfg), nil
}

func startImportServer(ln net.Listener, token string, req importRequest) (string, func() error, <-chan error, error) {
	prefix := "/" + token + "/"
	srv := &http.Server{Handler: importHandler(req, prefix)}
	errCh := make(chan error, 1)
	go serveImportHTTP(srv, ln, errCh)
	base, err := importBaseURL(ln.Addr().String(), req.opt, prefix)
	if err != nil {
		return "", nil, nil, joinCloseErr(err, "close import file server", closeImportServer(srv))
	}
	logf("serving the backup at %s for IMPORT", base)
	return base, func() error { return closeImportServer(srv) }, errCh, nil
}

func closeImportServer(srv *http.Server) error {
	shut, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return srv.Shutdown(shut)
}

func importBaseURL(bound string, opt RestoreOptions, prefix string) (string, error) {
	hostport, err := advertisedHostport(bound, opt.ServeAdvertise)
	if err != nil {
		return "", err
	}
	return importScheme(opt) + "://" + hostport + prefix, nil
}

func advertisedHostport(bound, advertise string) (string, error) {
	if advertise == "" {
		return bound, nil
	}
	if _, _, err := net.SplitHostPort(advertise); err == nil {
		return advertise, nil
	}
	_, port, err := net.SplitHostPort(bound)
	if err != nil {
		return "", fmt.Errorf("--%s %q: %w", flagServeAdvertise, advertise, err)
	}
	return net.JoinHostPort(strings.Trim(advertise, "[]"), port), nil
}

func importHandler(req importRequest, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
		if r.URL.Path == "" || strings.Contains(r.URL.Path, "..") {
			http.NotFound(w, r)
			return
		}
		if req.root.Kind == "file" {
			serveLocalImportFile(w, r, req)
			return
		}
		serveStoredObject(w, r, req)
	})
}

func serveLocalImportFile(w http.ResponseWriter, r *http.Request, req importRequest) {
	path := req.root.join(req.base + "/" + strings.TrimPrefix(r.URL.Path, "/"))
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path)
}

func serveImportHTTP(srv *http.Server, ln net.Listener, errCh chan<- error) {
	err := srv.Serve(ln)
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return
	}
	select {
	case errCh <- err:
	default:
	}
}

func importScheme(opt RestoreOptions) string {
	if opt.ServeTLSCert != "" || opt.ServeTLSKey != "" {
		return "https"
	}
	return "http"
}

func serveToken() (string, error) {
	var raw [16]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("create import URL token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func serveStoredObject(w http.ResponseWriter, r *http.Request, req importRequest) {
	rel := strings.TrimPrefix(r.URL.Path, "/")
	if rel == "" || strings.Contains(rel, "..") {
		http.NotFound(w, r)
		return
	}
	key := req.base + "/" + rel
	n, err := req.store.Size(r.Context(), key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rc, err := req.store.Open(r.Context(), key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
	_, _ = io.Copy(w, rc)
}

func importTable(ctx context.Context, req importRequest, httpBase string, table TableEntry) error {
	if !req.selected[table.Database] || table.RowCount == 0 {
		return nil
	}
	uris, err := importURIs(ctx, req, httpBase, table)
	if err != nil {
		return err
	}
	logf("importing %s", table.qualified())
	stmt := importDataStatement(table, uris, req.manifest.Compression)
	_, err = req.db.exec(ctx, stmt)
	if err != nil {
		return importReachError(table, req.opt, err)
	}
	return nil
}

func importReachError(table TableEntry, opt RestoreOptions, cause error) error {
	name, addr := importReachFlag(opt)
	return fmt.Errorf("IMPORT INTO %s failed. The database node must be able to read the backup URL. For a backup that lives only on this machine, the node must reach %s (%s). --load=copy is not a workaround: it is refused because of known BYTES and STRING COLLATE bugs. Error: %s",
		table.qualified(), name, addr, scrubSecrets(cause.Error()))
}

func importReachFlag(opt RestoreOptions) (string, string) {
	if opt.ServeAddr != "" {
		return "--" + flagServeAddr, opt.ServeAddr
	}
	return "--" + flagImportListen, opt.ImportListen
}

func importURIs(ctx context.Context, req importRequest, httpBase string, table TableEntry) ([]string, error) {
	s3s, _ := req.store.(*s3Store)
	var uris []string
	for _, f := range table.Files {
		u, err := oneImportURI(ctx, req.root, s3s, httpBase, req.base, f.Path)
		if err != nil {
			return nil, err
		}
		uris = append(uris, u)
	}
	return uris, nil
}

func oneImportURI(ctx context.Context, root Location, s3s *s3Store, httpBase, base, path string) (string, error) {
	if httpBase != "" {
		return httpBase + "/" + path, nil
	}
	if root.Kind == "s3" {
		return s3s.importURL(ctx, base+"/"+path)
	}
	return "", fmt.Errorf("cannot IMPORT from %s", root.Kind)
}

func importDataStatement(table TableEntry, uris []string, compression string) string {
	quoted := make([]string, len(uris))
	for i, u := range uris {
		quoted[i] = quoteLiteral(u)
	}
	cols := make([]string, len(table.Columns))
	for i, c := range table.Columns {
		cols[i] = quoteIdent(c)
	}
	with := "nullif = '\\N'"
	if compression == "gzip" {
		with = "decompress = 'gzip', nullif = '\\N'"
	}
	return fmt.Sprintf("IMPORT INTO %s (%s) PGCOPY DATA (%s) WITH %s",
		qualified(table.Database, table.Schema, table.Name),
		strings.Join(cols, ", "),
		strings.Join(quoted, ", "),
		with,
	)
}

func loadCopy(ctx context.Context, db *database, store Store, base string, manifest Manifest, selected map[string]bool) ([]string, error) {
	for _, table := range manifest.Tables {
		if !selected[table.Database] || table.RowCount == 0 {
			continue
		}
		if err := copyTable(ctx, db, store, base, manifest, table); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func copyTable(ctx context.Context, db *database, store Store, base string, manifest Manifest, table TableEntry) error {
	job := copyFile{
		db: db, store: store, base: base, manifest: manifest, table: table,
		sql: copyFromSQL(table),
	}
	for _, f := range table.Files {
		job.file = f
		if err := copyTableFile(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

// copyFile is one COPY FROM STDIN of a backed-up table file.
type copyFile struct {
	db       *database
	store    Store
	base     string
	manifest Manifest
	table    TableEntry
	file     FileDigest
	sql      string
}

func copyFromSQL(table TableEntry) string {
	cols := make([]string, len(table.Columns))
	for i, c := range table.Columns {
		cols[i] = quoteIdent(c)
	}
	return fmt.Sprintf("COPY %s (%s) FROM STDIN",
		qualified(table.Database, table.Schema, table.Name),
		strings.Join(cols, ", "),
	)
}

func copyTableFile(ctx context.Context, job copyFile) error {
	rc, err := job.store.Open(ctx, job.base+"/"+job.file.Path)
	if err != nil {
		return err
	}
	defer rc.Close()
	src, gz, err := openCopySource(rc, job.manifest, job.file.Path)
	if err != nil {
		return err
	}
	if gz != nil {
		defer gz.Close()
	}
	src, err = wrapArrayCopy(src, job.table)
	if err != nil {
		return err
	}
	logf("copying %s", job.table.qualified())
	if err := job.db.copyFrom(ctx, bufio.NewReader(src), job.sql); err != nil {
		return fmt.Errorf("COPY %s: %w", job.table.qualified(), err)
	}
	return nil
}

func openCopySource(rc io.Reader, manifest Manifest, path string) (io.Reader, *gzip.Reader, error) {
	if manifest.Compression != "gzip" && !strings.HasSuffix(path, ".gz") {
		return rc, nil, nil
	}
	gz, err := gzip.NewReader(rc)
	if err != nil {
		return nil, nil, err
	}
	return gz, gz, nil
}

func wrapArrayCopy(src io.Reader, table TableEntry) (io.Reader, error) {
	if !hasArrayColumn(table.ArraySQL) {
		return src, nil
	}
	if len(table.ArraySQL) != len(table.Columns) {
		return nil, fmt.Errorf("COPY %s: array_sql does not match the column list", table.qualified())
	}
	return newArrayCopyReader(src, table.ArraySQL), nil
}

func incompatibleError(problems []Problem) error {
	var b strings.Builder
	b.WriteString("restore stopped. The target rejected these objects. Nothing was dropped to hide them:\n")
	for _, p := range problems {
		fmt.Fprintf(&b, "- %s (%s): %s\n", p.Object, p.Kind, oneLine(p.Error))
	}
	return fmt.Errorf("%s", strings.TrimSpace(b.String()))
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 400 {
		return s[:400] + "..."
	}
	return s
}

func resolveBackup(ctx context.Context, root Location, src string) (Location, string, error) {
	// src is the original user string. root is its parsed form.
	// A path ending in /latest or /latest.json is a pointer.
	trimmed := strings.TrimRight(src, "/")
	baseName := trimmed
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		baseName = trimmed[i+1:]
	}
	if baseName == "latest" || baseName == "latest.json" {
		parent := strings.TrimSuffix(trimmed, "/"+baseName)
		parentLoc, err := parseLocation(parent, root.Region, root.Endpoint, root.SSE, root.KMSKeyID, root.ImportAuth)
		if err != nil {
			return Location{}, "", err
		}
		parentLoc.AllowUnsafeOverwrite = root.AllowUnsafeOverwrite
		store, err := openStore(ctx, parentLoc)
		if err != nil {
			return Location{}, "", err
		}
		rc, err := store.Open(ctx, "latest.json")
		if err != nil {
			return Location{}, "", fmt.Errorf("read latest pointer: %w", err)
		}
		defer rc.Close()
		var ptr LatestPointer
		if err := json.NewDecoder(rc).Decode(&ptr); err != nil {
			return Location{}, "", fmt.Errorf("latest pointer: %w", err)
		}
		if !ptr.Complete || ptr.Timestamp == "" {
			return Location{}, "", fmt.Errorf("latest pointer is not a complete backup")
		}
		return parentLoc, ptr.Timestamp, nil
	}
	// The user passed the timestamp directory. The store root is the parent
	// that contains timestamp folders when the last element looks like a timestamp,
	// otherwise the path itself is the backup directory.
	if looksLikeTimestamp(baseName) {
		parent := strings.TrimSuffix(trimmed, "/"+baseName)
		parentLoc, err := parseLocation(parent, root.Region, root.Endpoint, root.SSE, root.KMSKeyID, root.ImportAuth)
		if err != nil {
			return Location{}, "", err
		}
		parentLoc.AllowUnsafeOverwrite = root.AllowUnsafeOverwrite
		return parentLoc, baseName, nil
	}
	return root, "", fmt.Errorf("restore --src must be a backup timestamp directory or a path ending in /latest")
}

func looksLikeTimestamp(s string) bool {
	_, ok := backupTime(s)
	return ok
}

func openBackup(ctx context.Context, root Location, timestamp string) (Store, string, error) {
	store, err := openStore(ctx, root)
	if err != nil {
		return nil, "", err
	}
	ok, err := store.Exists(ctx, timestamp+"/manifest.json")
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", fmt.Errorf("no manifest.json in %s/%s. An unfinished backup is not restored", root.String(), timestamp)
	}
	return store, timestamp, nil
}

func readManifest(ctx context.Context, store Store, base string) (Manifest, error) {
	var manifest Manifest
	rc, err := store.Open(ctx, base+"/manifest.json")
	if err != nil {
		return manifest, err
	}
	err = json.NewDecoder(rc).Decode(&manifest)
	rc.Close()
	if err != nil {
		return manifest, fmt.Errorf("manifest.json: %w", err)
	}
	if manifest.FormatVersion != formatVersion {
		return manifest, fmt.Errorf("backup format version %d is not supported (this tool reads version %d)", manifest.FormatVersion, formatVersion)
	}
	return manifest, nil
}

func readObjects(ctx context.Context, store Store, base string, manifest Manifest) (ObjectsFile, error) {
	var objects ObjectsFile
	body, err := store.Open(ctx, base+"/"+manifest.ObjectsFile.Path)
	if err != nil {
		return objects, err
	}
	err = json.NewDecoder(body).Decode(&objects)
	body.Close()
	if err != nil {
		return objects, fmt.Errorf("objects.json: %w", err)
	}
	return objects, nil
}
