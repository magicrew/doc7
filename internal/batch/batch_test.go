package batch

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/magicrew/doc7/internal/detect"
	"github.com/magicrew/doc7/internal/extract"
	"github.com/magicrew/doc7/internal/render"
	"github.com/magicrew/doc7/internal/vlm"
)

func TestRunReusesCompletedNativeDocumentOnSecondRun(t *testing.T) {
	root := t.TempDir()
	inputDir := filepath.Join(root, "documents")
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "note.md"), []byte("# Title\n\nBody text.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Page metadata is recorded relative to the output directory, so the cache must
	// not depend on where the process happens to be running from.
	t.Chdir(t.TempDir())

	options := Options{OutputRoot: filepath.Join(root, "out")}
	if _, err := Run(context.Background(), inputDir, options); err != nil {
		t.Fatal(err)
	}
	second, err := Run(context.Background(), inputDir, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 {
		t.Fatalf("second run items = %d, want 1", len(second.Items))
	}
	if second.Items[0].Status != "cached" {
		t.Fatalf("second run status = %q, want %q", second.Items[0].Status, "cached")
	}
}

func TestMatchesGenerationResolvesPageMetaAgainstOutputDir(t *testing.T) {
	outputDir := t.TempDir()
	t.Chdir(t.TempDir())

	input := detect.Input{
		Path:   filepath.Join(outputDir, "report.pdf"),
		Name:   "report.pdf",
		Kind:   detect.KindPDF,
		SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}
	options := Options{
		Render:    render.Options{DPI: 200},
		VLMConfig: vlm.Config{Provider: "openai-compatible", BaseURL: "http://127.0.0.1:1234/v1", Model: "test-model", MaxTokens: 4096},
	}
	prompt, err := extract.PromptForInput(options.PromptName, options.PromptFile, input.Kind)
	if err != nil {
		t.Fatal(err)
	}
	promptSHA256 := extract.PagePromptHash(prompt, "")
	cacheKey := extract.VisualCacheKey(
		"image-sha256",
		promptSHA256,
		options.VLMConfig.Provider,
		options.VLMConfig.BaseURL,
		options.VLMConfig.Model,
		effectiveImageDetail(options.VLMConfig.ImageDetail),
		options.Render.DPI,
		options.VLMConfig.MaxTokens,
		effectiveMaxImageBytes(options.VLMConfig.MaxImageBytes),
		options.VLMConfig.ContextFallbacks,
		options.VLMConfig.MinImageDimension,
	)

	metaPath := filepath.Join(outputDir, "meta", "page_001.json")
	if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPageMeta(t, metaPath, extract.PageMeta{
		Page:         1,
		ImageSHA256:  "image-sha256",
		CacheKey:     cacheKey,
		PromptSHA256: promptSHA256,
		Status:       extract.StatusSuccess,
	})

	manifest := extract.Manifest{Mode: "render", Input: input}
	manifest.Render.DPI = options.Render.DPI
	manifest.Render.ImageFormat = "none"
	manifest.VLM.Provider = options.VLMConfig.Provider
	manifest.VLM.BaseURL = vlm.RedactedEndpoint(options.VLMConfig.BaseURL)
	manifest.VLM.Model = options.VLMConfig.Model
	manifest.VLM.PromptName = "auto"
	manifest.VLM.ImageDetail = effectiveImageDetail(options.VLMConfig.ImageDetail)
	manifest.VLM.MaxImageBytes = effectiveMaxImageBytes(options.VLMConfig.MaxImageBytes)
	manifest.VLM.MaxTokens = options.VLMConfig.MaxTokens
	manifest.VLM.OutputNormalization = extract.VisualNormalizationVersion()
	manifest.Pages = []extract.ManifestPage{{
		Page:         1,
		MarkdownPath: "pages/page_001.md",
		MetaPath:     "meta/page_001.json",
		Status:       extract.StatusSuccess,
		CacheKey:     cacheKey,
	}}

	if !matchesGeneration(input, manifest, outputDir, options) {
		t.Fatal("matchesGeneration = false, want true for an unchanged rendered generation")
	}
}

func writeTestPageMeta(t *testing.T, path string, meta extract.PageMeta) {
	t.Helper()
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
