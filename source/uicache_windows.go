//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// uiCacheDefaultDirs lists Edge profile sub-directories that are recreated
// automatically. Local Storage / Storage / Preferences are intentionally kept.
var uiCacheDefaultDirs = []string{
	"Cache", "Code Cache", "GPUCache", "DawnGraphiteCache", "DawnWebGPUCache",
	"Service Worker", "Shared Dictionary", "Site Characteristics Database",
	"optimization_guide_hint_cache_store", "EntityExtraction", "AutofillAiModelCache",
	"Feature Engagement Tracker", "Segmentation Platform", "JumpListIconsRecentWorkspacesV2",
	"EdgeCoupons", "EdgeWallet", "EdgeJourneys", "parcel_tracking_db", "discounts_db",
	"discount_infos_db", "commerce_subscription_db", "BudgetDatabase", "Nurturing",
	"DualEngine", "EdgeSessions", "Workspaces", "blob_storage",
	"EdgePushStorageWithConnectTokenAndKey", "Sync Data", "WebStorage",
	"Session Storage", "AutofillStrikeDatabase", "ClientCertificates",
	"Extension Rules", "Extension Scripts", "Extensions", "PersistentOriginTrials",
	"Media Cache",
}

// cleanUiCache removes Edge (--app) cache data inside the isolated ui-profile:
// everything at the profile root except "Default", plus the known cache
// folders inside Default. Best effort: locked files are skipped and retried
// on the next round (Edge may still be exiting right after the window closes).
func cleanUiCache(profileDir string, rounds int) {
	if profileDir == "" {
		return
	}
	if _, err := os.Stat(profileDir); err != nil {
		return
	}
	if rounds < 1 {
		rounds = 1
	}
	for r := 0; r < rounds; r++ {
		leftover := false
		if entries, err := os.ReadDir(profileDir); err == nil {
			for _, e := range entries {
				if e.IsDir() && strings.EqualFold(e.Name(), "Default") {
					continue
				}
				if err := os.RemoveAll(filepath.Join(profileDir, e.Name())); err != nil {
					leftover = true
				}
			}
		} else {
			leftover = true
		}
		def := filepath.Join(profileDir, "Default")
		for _, name := range uiCacheDefaultDirs {
			if err := os.RemoveAll(filepath.Join(def, name)); err != nil {
				leftover = true
			}
		}
		if !leftover {
			break
		}
		if r < rounds-1 {
			time.Sleep(350 * time.Millisecond)
		}
	}
}