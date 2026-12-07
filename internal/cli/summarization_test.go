package cli

import "testing"

func TestSummarizationCLI(t *testing.T) {
	c, err := ParseConfig([]string{"--model", "test-model", "--summarize", "--summary-trigger-ratio", "0.6", "--summary-keep-recent", "3", "--summary-max-output-tokens", "512", "--phase-model", "summary=test-model", "diagnose"})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Summarization.Enabled || c.Summarization.TriggerRatio != 0.6 || c.Summarization.KeepRecent != 3 || c.Summarization.MaxOutputTokens != 512 || c.PhaseModels["summary"] != "test-model" {
		t.Fatalf("incorrect config: %+v", c.Summarization)
	}
	if _, err := ParseConfig([]string{"--model", "test-model", "--summarize", "--summary-keep-recent", "0", "diagnose"}); err == nil {
		t.Fatal("invalid keepRecent accepted")
	}
	c, err = ParseConfig([]string{"--model", "test-model", "diagnose"})
	if err != nil || c.Summarization.Enabled {
		t.Fatal("default must be disabled", err)
	}
}
