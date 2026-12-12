package commands

import (
	"encoding/hex"
	"strings"
)

// Unity 2022.3 expands GUID-only script and plugin metadata during import.
// Match only the two default importer blocks observed in a clean project.
// Never ignore a changed GUID, custom importer, or explicit package setting.
func unityExpandedImporter(name string, installed, shipped []byte) bool {
	var importer string
	switch {
	case strings.HasSuffix(name, ".cs.meta"):
		importer = defaultMonoImporter
	case strings.HasSuffix(name, ".dll.meta"):
		importer = defaultPluginImporter
	default:
		return false
	}
	const prefix = "fileFormatVersion: 2\nguid: "
	if len(shipped) > 128 || len(installed) > 2048 {
		return false
	}
	header := strings.TrimSuffix(strings.ReplaceAll(string(shipped), "\r\n", "\n"), "\n")
	if !strings.HasPrefix(header, prefix) || len(header) != len(prefix)+32 {
		return false
	}
	if _, err := hex.DecodeString(header[len(prefix):]); err != nil {
		return false
	}
	expanded := strings.ReplaceAll(string(installed), "\r\n", "\n")
	expanded = strings.ReplaceAll(expanded, ": \n", ":\n")
	return strings.TrimSuffix(expanded, "\n") == header+"\n"+importer
}

const defaultMonoImporter = `MonoImporter:
  externalObjects: {}
  serializedVersion: 2
  defaultReferences: []
  executionOrder: 0
  icon: {instanceID: 0}
  userData:
  assetBundleName:
  assetBundleVariant:`

const defaultPluginImporter = `PluginImporter:
  externalObjects: {}
  serializedVersion: 2
  iconMap: {}
  executionOrder: {}
  defineConstraints: []
  isPreloaded: 0
  isOverridable: 1
  isExplicitlyReferenced: 0
  validateReferences: 1
  platformData:
  - first:
      Any:
    second:
      enabled: 1
      settings: {}
  - first:
      Editor: Editor
    second:
      enabled: 0
      settings:
        DefaultValueInitialized: true
  - first:
      Windows Store Apps: WindowsStoreApps
    second:
      enabled: 0
      settings:
        CPU: AnyCPU
  userData:
  assetBundleName:
  assetBundleVariant:`
