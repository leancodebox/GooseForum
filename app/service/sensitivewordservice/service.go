package sensitivewordservice

import (
	"sort"
	"strings"
	"sync"

	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
)

type Result struct {
	Passed       bool
	Content      string
	MatchedWords []string
	Reason       string
}

// Published dictionaries are immutable; readers share the index without copying it.
var dictionary struct {
	sync.Mutex
	index *wordIndex
}

func Refresh() error {
	dictionary.Lock()
	defer dictionary.Unlock()
	index, err := loadWords()
	dictionary.index = index
	return err
}

func loadWords() (*wordIndex, error) {
	list, err := sensitiveWord.LoadEnabled()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool { return len(list[i].Word) > len(list[j].Word) })
	return buildIndex(list), nil
}

func Check(content string) Result {
	dictionary.Lock()
	if dictionary.index == nil {
		loaded, err := loadWords()
		if err != nil {
			dictionary.Unlock()
			return Result{Passed: false, Content: content, Reason: "sensitive word dictionary unavailable"}
		}
		dictionary.index = loaded
	}
	index := dictionary.index
	dictionary.Unlock()
	return index.check(content)
}

type wordIndex struct {
	words []sensitiveWord.Entity
	first *[256]*node
}

type node struct {
	next  map[byte]*node
	rules []int
}

func buildIndex(words []sensitiveWord.Entity) *wordIndex {
	idx := &wordIndex{words: words}
	// Small dictionaries benefit from the optimized strings.Contains scan.
	if len(words) < 32 {
		return idx
	}
	idx.first = new([256]*node)
	for i, rule := range words {
		w := rule.Word
		if w == "" {
			continue
		}
		if idx.first[w[0]] == nil {
			idx.first[w[0]] = &node{}
		}
		n := idx.first[w[0]]
		for j := 1; j < len(w); j++ {
			if n.next == nil {
				n.next = make(map[byte]*node)
			}
			if n.next[w[j]] == nil {
				n.next[w[j]] = &node{}
			}
			n = n.next[w[j]]
		}
		n.rules = append(n.rules, i)
	}
	return idx
}

func (idx *wordIndex) matches(content string) []bool {
	// Start at every byte to include overlapping matches. Apply each rule
	// once in dictionary order, regardless of where it first appeared.
	var matched []bool
	for i := 0; i < len(content); i++ {
		n := idx.first[content[i]]
		for j := i + 1; n != nil; j++ {
			for _, id := range n.rules {
				if matched == nil {
					matched = make([]bool, len(idx.words))
				}
				matched[id] = true
			}
			if j == len(content) || n.next == nil {
				break
			}
			n = n.next[content[j]]
		}
	}
	return matched
}

func (idx *wordIndex) check(content string) Result {
	result := Result{Passed: true, Content: content}
	var matched []bool
	if idx.first != nil {
		matched = idx.matches(content)
		if matched == nil {
			return result
		}
	}
	var replacements []string
	for i, word := range idx.words {
		if matched != nil {
			if !matched[i] {
				continue
			}
		} else if word.Word == "" || !strings.Contains(content, word.Word) {
			continue
		}
		result.MatchedWords = append(result.MatchedWords, word.Word)
		switch word.Action {
		case sensitiveWord.ActionReplace:
			replacements = append(replacements, word.Word, word.Replacement)
		case sensitiveWord.ActionRecord:
		default:
			result.Passed = false
		}
	}
	// One pass prevents replacement text from being processed by another rule.
	if len(replacements) > 0 {
		result.Content = strings.NewReplacer(replacements...).Replace(content)
	}
	if len(result.MatchedWords) > 0 {
		result.Reason = "matched sensitive words: " + strings.Join(result.MatchedWords, ", ")
	}
	return result
}
