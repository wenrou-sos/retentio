package domain

import "testing"

func TestParseClassification(t *testing.T) {
	cases := []struct {
		raw     string
		want    Classification
		wantErr bool
	}{
		{"public", ClassificationPublic, false},
		{"  INTERNAL ", ClassificationInternal, false},
		{"Confidential", ClassificationConfidential, false},
		{"RESTRICTED", ClassificationRestricted, false},
		{"secret", "", true},
		{"", "", true},
	}
	for _, tc := range cases {
		got, err := ParseClassification(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseClassification(%q) 应报错", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseClassification(%q) 报错: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseClassification(%q) = %q, 期望 %q", tc.raw, got, tc.want)
		}
	}
}

func TestClassificationRankOrdering(t *testing.T) {
	if !ClassificationConfidential.AtLeast(ClassificationInternal) {
		t.Fatal("confidential 应高于 internal")
	}
	if ClassificationPublic.AtLeast(ClassificationInternal) {
		t.Fatal("public 不应高于 internal")
	}
}
