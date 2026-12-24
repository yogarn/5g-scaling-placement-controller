package config

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// cek config.yaml di repo kebaca dan nilainya sesuai
func TestRepoConfigAndManifestLoad(t *testing.T) {
	// config.yaml yg ada di root repo
	cfgPath := filepath.Join("..", "..", "..", "config.yaml")
	s, err := LoadSettings(cfgPath)
	if err != nil {
		t.Fatalf("LoadSettings(%s) failed: %v", cfgPath, err)
	}
	if s.SchedulerName != "mec-placement-scheduler" {
		t.Fatalf("SchedulerName = %q, want mec-placement-scheduler", s.SchedulerName)
	}
	// minimal 1 rps, batas delta 0.05, umur data maksimal 15 detik
	if s.QMin != 1.0 || s.MinImprovement != 0.05 || s.TelemetryMaxAgeSeconds != 15.0 || s.MobilityAgeQuery == "" {
		t.Fatalf("unexpected scoring defaults: q_min=%v min_improvement=%v telemetry_max_age_seconds=%v mobility_age_query=%q",
			s.QMin, s.MinImprovement, s.TelemetryMaxAgeSeconds, s.MobilityAgeQuery)
	}
	// cek deployment yg dituju benar
	ns, name, err := WorkloadIdentity(s.Manifest, s.Namespace)
	if err != nil {
		t.Fatalf("WorkloadIdentity(%s) failed: %v", s.Manifest, err)
	}
	if ns != "services" || name != "mec-placement-pedestrian-detection" {
		t.Fatalf("got (%q, %q), want (services, mec-placement-pedestrian-detection)", ns, name)
	}
}

// cek config di deploy.yaml kebaca dan nunjuk ke deployment yg benar
func TestDeployConfigMapLoadsCleanly(t *testing.T) {
	deployPath := filepath.Join("..", "..", "deploy.yaml")
	f, err := os.Open(deployPath)
	if err != nil {
		t.Fatalf("open deploy.yaml: %v", err)
	}
	defer f.Close()

	// deploy.yaml isinya beberapa objek sekaligus, jadi dibaca satu satu
	dec := yaml.NewDecoder(f)
	var cfgYAML, manifestYAML string
	foundDeployment := false
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode deploy.yaml: %v", err)
		}
		if doc == nil {
			continue
		}
		// ambil config.yaml dan manifest.yaml dari dalam configmap
		if doc["kind"] == "ConfigMap" {
			data, _ := doc["data"].(map[string]any)
			cfgYAML, _ = data["config.yaml"].(string)
			manifestYAML, _ = data["manifest.yaml"].(string)
		}
		if doc["kind"] == "Deployment" {
			foundDeployment = true
		}
	}
	if !foundDeployment || cfgYAML == "" || manifestYAML == "" {
		t.Fatalf("deploy.yaml must define Deployment and placement-controller-config data")
	}

	// tulis ke file sementara, path manifest nya disesuaiin
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(cfgYAML), &raw); err != nil {
		t.Fatal(err)
	}
	raw["manifest"] = manifestPath
	rewritten, err := yaml.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, rewritten, 0o600); err != nil {
		t.Fatal(err)
	}
	// baca pakai fungsi yg sama kayak program aslinya
	s, err := LoadSettings(cfgPath)
	if err != nil {
		t.Fatalf("LoadSettings from deploy ConfigMap failed: %v", err)
	}
	if !s.Mutate || s.Mode != "mobility-aware" || s.SchedulerName != "mec-placement-scheduler" {
		t.Fatalf("unexpected deploy settings: %+v", s)
	}
	ns, name, err := WorkloadIdentity(s.Manifest, s.Namespace)
	if err != nil || ns != "services" || name != "mec-placement-pedestrian-detection" {
		t.Fatalf("unexpected identity (%q, %q) err=%v", ns, name, err)
	}
}

// file config isinya campur: field yg dipakai sekarang (q_min, min_improvement, dst) harus kebaca
// field dari versi lama (locality_weight, resource_weights, dst) diabaikan, ga bikin error
func TestLoadSettingsNewFieldsAndLegacyKeysIgnored(t *testing.T) {
	dir := t.TempDir()
	// bikin manifest sementara
	manifestPath := filepath.Join(dir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: app\n  namespace: services\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// core_nodes dan 4 baris terakhir itu field versi lama
	cfg := `
manifest: ` + manifestPath + `
prometheus_url: http://prom:9090
mode: mobility-aware
mutate: true
eligible_nodes: [gnb1, gnb-2, gnb-3, core-5g]
core_nodes: [core-5g]
q_min: 2.5
min_improvement: 0.10
telemetry_max_age_seconds: 20
cpu_utilization_query: cpu
mobility_query: mob
locality_weight: 0.4
resource_weights: {cpu: 0.5, memory: 0.5}
pod_share_scoring: true
zero_locality_nodes: [core-5g]
`
	cfgPath := filepath.Join(dir, "legacy.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings(cfgPath)
	if err != nil {
		t.Fatalf("LoadSettings rejected legacy keys: %v", err)
	}
	// angkanya sengaja beda dari nilai bawaan, biar ketahuan kalau beneran kebaca dari file
	if s.QMin != 2.5 || s.MinImprovement != 0.10 || s.TelemetryMaxAgeSeconds != 20 {
		t.Fatalf("unexpected new settings: %+v", s)
	}
}
