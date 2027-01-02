package archive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFileAssociationsAreSupported(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		FileAssociations []struct {
			Ext []string `json:"ext"`
		} `json:"fileAssociations"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, fa := range cfg.FileAssociations {
		for _, ext := range fa.Ext {
			format := Detect("sample." + ext)
			switch format {
			case ZIP, TAR, TARGZ, GZ, RAR, SevenZ:
			default:
				t.Errorf("file association %q resolves to %q, which archive.Open does not support", ext, format)
			}
		}
	}
}
