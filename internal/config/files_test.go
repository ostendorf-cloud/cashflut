// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/config"
)

func storeSettings() map[string]string {
	return map[string]string{ //nolint:gosec // Made up values.
		"CASHFLUT_OBJECT_STORE_ENDPOINT": "http://s3:8333/", "CASHFLUT_OBJECT_STORE_BUCKET": "cashflut",
		"CASHFLUT_OBJECT_STORE_ACCESS_KEY": "key-id", "CASHFLUT_OBJECT_STORE_SECRET_KEY": "hunter2",
	}
}

func TestFileSettings(t *testing.T) {
	t.Parallel()
	load := func(extra map[string]string) (config.Files, error) {
		s, err := config.LoadService(environment(extra))
		return s.Files, err
	}

	if got, err := load(nil); err != nil || got != (config.Files{}) {
		t.Errorf("without settings: %v, %v", got, err)
	}
	got, err := load(storeSettings())
	if err != nil || got.Endpoint != "http://s3:8333" || got.Region != "us-east-1" || got.Bucket != "cashflut" || got.SecretKey.Reveal() != "hunter2" {
		t.Errorf("store: %v, %v", got, err)
	}
	if printed := fmt.Sprintf("%v %+v", got, got); strings.Contains(printed, "hunter2") {
		t.Errorf("a secret is printed: %s", printed)
	}
	dir := t.TempDir()
	if got, err = load(map[string]string{"CASHFLUT_FILE_FOLDER": dir}); err != nil || got.Folder != dir {
		t.Errorf("folder: %v, %v", got, err)
	}
	file := filepath.Join(dir, "key")
	if err := os.WriteFile(file, []byte("from-a-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := storeSettings()
	delete(env, "CASHFLUT_OBJECT_STORE_SECRET_KEY")
	env["CASHFLUT_OBJECT_STORE_SECRET_KEY_FILE"] = file
	if got, err = load(env); err != nil || got.SecretKey.Reveal() != "from-a-file" {
		t.Errorf("secret from the file: %v", err)
	}

	for name, tt := range map[string]struct {
		change map[string]string
		want   string
	}{
		"no bucket":      {map[string]string{"CASHFLUT_OBJECT_STORE_BUCKET": ""}, "OBJECT_STORE_BUCKET"},
		"no access key":  {map[string]string{"CASHFLUT_OBJECT_STORE_ACCESS_KEY": ""}, "OBJECT_STORE_ACCESS_KEY"},
		"no secret key":  {map[string]string{"CASHFLUT_OBJECT_STORE_SECRET_KEY": ""}, "OBJECT_STORE_SECRET_KEY"},
		"no scheme":      {map[string]string{"CASHFLUT_OBJECT_STORE_ENDPOINT": "s3:8333"}, "OBJECT_STORE_ENDPOINT"},
		"credentials":    {map[string]string{"CASHFLUT_OBJECT_STORE_ENDPOINT": "https://u:hunter2@s3"}, "OBJECT_STORE_ENDPOINT"}, //nolint:gosec // Made up.
		"both":           {map[string]string{"CASHFLUT_FILE_FOLDER": dir}, "FILE_FOLDER"},
		"a missing path": {map[string]string{"CASHFLUT_FILE_FOLDER": "/does/not/exist"}, "FILE_FOLDER"},
	} {
		env := storeSettings()
		maps.Copy(env, tt.change)
		_, err := load(env)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want an error for %s", name, err, tt.want)
		} else if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "s3:8333") {
			t.Errorf("%s: a secret or the endpoint is in %v", name, err)
		}
	}
}
