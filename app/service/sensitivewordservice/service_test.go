package sensitivewordservice

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
)

func TestReplacementDoesNotHideRejectOrCascade(t *testing.T) {
	words := []sensitiveWord.Entity{
		{Word: "bad", Action: sensitiveWord.ActionReject},
		{Word: "bad", Action: sensitiveWord.ActionReplace, Replacement: "safe"},
		{Word: "safe", Action: sensitiveWord.ActionReplace, Replacement: "changed"},
	}
	result := buildIndex(words).check("bad safe")
	if result.Passed || result.Content != "safe changed" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestRecordAndUnicodeReplacement(t *testing.T) {
	result := buildIndex([]sensitiveWord.Entity{
		{Word: "敏感词", Action: sensitiveWord.ActionReplace, Replacement: "***"},
		{Word: "记录", Action: sensitiveWord.ActionRecord},
	}).check("敏感词 记录")
	if !result.Passed || result.Content != "*** 记录" || len(result.MatchedWords) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func BenchmarkDictionary(b *testing.B) {
	words := make([]sensitiveWord.Entity, 10000)
	for i := range words {
		words[i] = sensitiveWord.Entity{Word: fmt.Sprintf("blocked-%05d", i), Action: sensitiveWord.ActionReject}
	}
	content := strings.Repeat("ordinary forum content ", 2200)
	idx := buildIndex(words)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx.check(content)
	}
}

func TestIndexedMatchesAgreeWithLinearScan(t *testing.T) {
	words := []sensitiveWord.Entity{
		{Word: "敏感词", Action: sensitiveWord.ActionReplace, Replacement: "safe"},
		{Word: "敏感", Action: sensitiveWord.ActionReject},
		{Word: "感词", Action: sensitiveWord.ActionRecord},
		{Word: "aba", Action: sensitiveWord.ActionReplace, Replacement: "敏感"},
		{Word: "aba", Action: sensitiveWord.ActionReject},
		{Word: "bab", Action: sensitiveWord.ActionRecord},
		{},
	}
	linear := buildIndex(words)
	index := buildIndex(append(words, make([]sensitiveWord.Entity, 100)...))
	for _, content := range []string{"", "ab", "ababa敏感词敏感词", "敏感", "感词aba", "ordinary text"} {
		if got, want := index.check(content), linear.check(content); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: got %+v, want %+v", content, got, want)
		}
	}
}

func BenchmarkMixedDictionary(b *testing.B) {
	words := make([]sensitiveWord.Entity, 10000)
	for i := range words {
		words[i] = sensitiveWord.Entity{Word: fmt.Sprintf("%c%05d", 'a'+i%26, i), Action: sensitiveWord.ActionReject}
	}
	content := strings.Repeat("ordinary forum content ", 2200) + "a00000"
	for name, idx := range map[string]*wordIndex{"linear": {words: words}, "indexed": buildIndex(words)} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if idx.check(content).Passed {
					b.Fatal("missed reject rule")
				}
			}
		})
	}
}
