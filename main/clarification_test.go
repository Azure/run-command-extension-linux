package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Azure/run-command-extension-linux/pkg/errorutil"
	"github.com/go-kit/kit/log"
	"github.com/xeipuuv/gojsonschema"
)

func requireClarification(t *testing.T, want int, err error) {
	t.Helper()
	got, ok := errorutil.Find(err)
	if !ok || got != want {
		t.Fatalf("clarification = %d, %v (%v), want %d", got, ok, err, want)
	}
}

func TestSettingsClarifications(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings handlerSettings
		code     int
	}{
		{"missing command", handlerSettings{}, errorutil.MissingCommand},
		{"duplicate command", handlerSettings{publicSettings: publicSettings{CommandToExecute: "a"}, protectedSettings: protectedSettings{CommandToExecute: "b"}}, errorutil.DuplicateCommand},
		{"duplicate script", handlerSettings{publicSettings: publicSettings{Script: "a"}, protectedSettings: protectedSettings{Script: "b"}}, errorutil.DuplicateScript},
		{"command and script", handlerSettings{publicSettings: publicSettings{CommandToExecute: "a", Script: "b"}}, errorutil.CommandAndScript},
		{"partial credentials", handlerSettings{protectedSettings: protectedSettings{CommandToExecute: "a", StorageAccountName: "account"}}, errorutil.PartialStorageCredentials},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requireClarification(t, tt.code, tt.settings.validate())
		})
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "0.settings")
	ctx := log.NewContext(log.NewNopLogger())
	_, err := parseAndValidateSettings(ctx, dir, 0)
	requireClarification(t, errorutil.ReadSettingsFile, err)
	for _, tt := range []struct {
		document string
		code     int
	}{
		{"{", errorutil.InvalidSettingsJSON},
		{`{"runtimeSettings":[]}`, errorutil.InvalidRuntimeSettingsCount},
		{`{"runtimeSettings":[{"handlerSettings":{"publicSettings":{"commandToExecute":123}}}]}`, errorutil.SettingsSchemaViolation},
	} {
		if err := os.WriteFile(path, []byte(tt.document), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := parseAndValidateSettings(ctx, dir, 0)
		requireClarification(t, tt.code, err)
	}

	invalid := map[string]interface{}{"invalid": make(chan int)}
	requireClarification(t, errorutil.MarshalPublicSettings, validateSettingsSchema(invalid, nil))
	requireClarification(t, errorutil.MarshalProtectedSettings, validateSettingsSchema(nil, invalid))
	var pub publicSettings
	var prot protectedSettings
	requireClarification(t, errorutil.UnmarshalPublicSettings, UnmarshalHandlerSettings(map[string]interface{}{"commandToExecute": 1}, nil, &pub, &prot))
	requireClarification(t, errorutil.UnmarshalProtectedSettings, UnmarshalHandlerSettings(nil, map[string]interface{}{"commandToExecute": 1}, &pub, &prot))
	requireClarification(t, errorutil.LoadSettingsSchema, validateSettingsObject("test", "{", "{}"))
	schema, err := gojsonschema.NewSchema(gojsonschema.NewStringLoader(publicSettingsSchema))
	if err != nil {
		t.Fatal(err)
	}
	requireClarification(t, errorutil.InvalidSettingsDocument, validateObjectJSON(schema, "{"))
}

func TestProtectedSettingsClarifications(t *testing.T) {
	original := runSettingsCommand
	t.Cleanup(func() { runSettingsCommand = original })
	hs := handlerSettingsCommon{ProtectedSettingsBase64: "e30="}
	var result map[string]interface{}
	requireClarification(t, errorutil.MissingCertificateThumbprint, unmarshalProtectedSettings(t.TempDir(), hs, &result))
	hs.SettingsCertThumbprint = "test"
	hs.ProtectedSettingsBase64 = "%"
	requireClarification(t, errorutil.InvalidProtectedSettingsBase64, unmarshalProtectedSettings(t.TempDir(), hs, &result))
	hs.ProtectedSettingsBase64 = "e30="
	var commands []string
	runSettingsCommand = func(cmd *exec.Cmd) error {
		commands = append(commands, cmd.Args[1])
		return errors.New("mock decryption failure")
	}
	requireClarification(t, errorutil.DecryptProtectedSettings, unmarshalProtectedSettings(t.TempDir(), hs, &result))
	if strings.Join(commands, ",") != "cms,smime" {
		t.Fatalf("decryption fallback changed: %v", commands)
	}
	runSettingsCommand = func(cmd *exec.Cmd) error {
		_, err := io.WriteString(cmd.Stdout, "{")
		return err
	}
	requireClarification(t, errorutil.InvalidDecryptedSettingsJSON, unmarshalProtectedSettings(t.TempDir(), hs, &result))
	calls := 0
	runSettingsCommand = func(cmd *exec.Cmd) error {
		calls++
		if calls == 1 {
			return errors.New("cms unavailable")
		}
		_, err := io.WriteString(cmd.Stdout, `{"commandToExecute":"true"}`)
		return err
	}
	if err := unmarshalProtectedSettings(t.TempDir(), hs, &result); err != nil || calls != 2 {
		t.Fatalf("successful smime fallback became a failure: %v", err)
	}
}

func TestFilesystemClarifications(t *testing.T) {
	ctx := log.NewContext(log.NewNopLogger())
	create, remove, rename := createDataDirectory, removeDataDirectory, renameProcessedFile
	t.Cleanup(func() {
		createDataDirectory, removeDataDirectory, renameProcessedFile = create, remove, rename
	})
	failure := errors.New("mock filesystem failure")
	createDataDirectory = func(string, os.FileMode) error { return failure }
	removeDataDirectory = func(string) error { return failure }
	_, err := install(ctx, HandlerEnvironment{}, 0)
	requireClarification(t, errorutil.CreateDataDirectory, err)
	_, err = uninstall(ctx, HandlerEnvironment{}, 0)
	requireClarification(t, errorutil.RemoveDataDirectory, err)
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, []byte("not a sequence"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = checkAndSaveSeqNum(ctx, 0, blocker)
	requireClarification(t, errorutil.ReadSequence, err)
	_, err = checkAndSaveSeqNum(ctx, 0, filepath.Join(dir, "missing", "seq"))
	requireClarification(t, errorutil.SaveSequence, err)
	requireClarification(t, errorutil.CreateOutputDirectory, downloadFiles(ctx, filepath.Join(blocker, "output"), handlerSettings{}))
	_, err = urlToFileName("%")
	requireClarification(t, errorutil.InvalidFileURL, err)
	_, err = urlToFileName("https://example.test/")
	requireClarification(t, errorutil.MissingURLFileName, err)
	requireClarification(t, errorutil.InspectScriptFile, postProcessFile(filepath.Join(dir, "missing")))
	requireClarification(t, errorutil.ReadScriptFile, postProcessFile(filepath.Join(dir, "missing.sh")))
	script := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	renameProcessedFile = func(string, string) error { return failure }
	requireClarification(t, errorutil.PostprocessScriptFile, postProcessFile(script))
	_, _, err = writeTempScript(strings.Repeat("x", maxScriptSize+1), dir, false)
	requireClarification(t, errorutil.ScriptTooLarge, err)
	_, _, err = writeTempScript("e30=", blocker, true)
	requireClarification(t, errorutil.CreateScriptFile, err)
}

func TestScriptClarifications(t *testing.T) {
	_, _, err := decodeScript("%")
	requireClarification(t, errorutil.InvalidScriptBase64, err)
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte("echo test")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	corrupt := compressed.Bytes()
	corrupt[len(corrupt)-1] ^= 0xff
	_, _, err = decodeScript(base64.StdEncoding.EncodeToString(corrupt))
	requireClarification(t, errorutil.DecompressScript, err)
	if _, _, err := decodeScript(base64.StdEncoding.EncodeToString([]byte("not gzip"))); err != nil {
		t.Fatalf("optional gzip detection became a failure: %v", err)
	}

	dir := t.TempDir()
	requireClarification(t, errorutil.OpenStdout, ExecCmdInDir("true", filepath.Join(dir, "missing")))
	if err := os.Mkdir(filepath.Join(dir, "stderr"), 0700); err != nil {
		t.Fatal(err)
	}
	requireClarification(t, errorutil.OpenStderr, ExecCmdInDir("true", dir))
	code, err := Exec("exit 7", dir, discardWriteCloser{}, discardWriteCloser{})
	requireClarification(t, errorutil.CommandExit, err)
	if code != 7 || err.Error() != "command terminated with exit status=7" {
		t.Fatalf("exit behavior changed: %d, %v", code, err)
	}
	_, err = Exec("true", filepath.Join(dir, "missing"), discardWriteCloser{}, discardWriteCloser{})
	requireClarification(t, errorutil.StartCommand, err)
}

type discardWriteCloser struct{}

func (discardWriteCloser) Write(p []byte) (int, error) { return len(p), nil }
func (discardWriteCloser) Close() error                { return nil }

func TestStatusClarification(t *testing.T) {
	ctx := log.NewContext(log.NewNopLogger())
	for _, tt := range []struct {
		name string
		err  error
		code int
	}{
		{"customer", errCmdMissing, errorutil.MissingCommand},
		{"system", validateSettingsObject("test", "{", "{}"), errorutil.LoadSettingsSchema},
		{"unclassified", errors.New("original failure"), 0},
		{"nil", nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := HandlerEnvironment{}
			env.HandlerEnvironment.StatusFolder = t.TempDir()
			if err := reportStatus(ctx, env, 2, StatusError, cmdEnable, "unchanged message", tt.err); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(env.HandlerEnvironment.StatusFolder, "2.status"))
			if err != nil {
				t.Fatal(err)
			}
			var report StatusReport
			if err := json.Unmarshal(b, &report); err != nil {
				t.Fatal(err)
			}
			status := report[0].Status
			if status.Status != StatusError || status.FormattedMessage.Message != "Enable failed: unchanged message" {
				t.Fatalf("existing status changed: %+v", status)
			}
			if tt.code == 0 {
				if strings.Contains(string(b), `"substatus"`) {
					t.Fatal("added clarification to unclassified status")
				}
			} else if len(status.Substatuses) != 1 || status.Substatuses[0] != (Substatus{
				Name: errorClarificationSubstatusName, Status: "error", Code: tt.code,
			}) {
				t.Fatalf("incorrect clarification JSON: %s", b)
			}
		})
	}
	for _, statusType := range []Type{StatusSuccess, StatusTransitioning} {
		b, err := NewStatus(statusType, "Enable", "original").marshal()
		if err != nil || strings.Contains(string(b), `"substatus"`) {
			t.Fatalf("changed non-error status: %s, %v", b, err)
		}
	}
}

func TestEnableStillSucceedsAfterScriptFailure(t *testing.T) {
	originalData, originalPID, originalTelemetry := dataDir, pidFilePath, telemetry
	dir := t.TempDir()
	dataDir, pidFilePath = dir, filepath.Join(dir, "pid")
	telemetry = func(string, string, bool, time.Duration) error { return nil }
	t.Cleanup(func() { dataDir, pidFilePath, telemetry = originalData, originalPID, originalTelemetry })
	ctx := log.NewContext(log.NewNopLogger())
	env := HandlerEnvironment{}
	env.HandlerEnvironment.ConfigFolder = t.TempDir()
	for _, settings := range []string{
		`{"commandToExecute":"echo original-output; exit 7"}`,
		`{"script":"%"}`,
	} {
		document := `{"runtimeSettings":[{"handlerSettings":{"publicSettings":` + settings + `}}]}`
		if err := os.WriteFile(filepath.Join(env.HandlerEnvironment.ConfigFolder, "0.settings"), []byte(document), 0600); err != nil {
			t.Fatal(err)
		}
		msg, err := enable(ctx, env, 0)
		if err != nil || !strings.Contains(msg, "[stdout]") || !strings.Contains(msg, "[stderr]") {
			t.Fatalf("script failure changed enable behavior: %q, %v", msg, err)
		}
		if strings.Contains(settings, "original-output") && !strings.Contains(msg, "original-output") {
			t.Fatalf("lost script output: %q", msg)
		}
	}
}
