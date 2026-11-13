package bridge

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/arjuna-dev/sheep/internal/conversations"
	"github.com/arjuna-dev/sheep/internal/projects"
)

type SearchResult struct {
	Conversation conversations.Decorated `json:"conversation"`
	Project      string                  `json:"project,omitempty"`
	Snippet      string                  `json:"snippet"`
	Score        int                     `json:"score"`
}

type searchDocument struct {
	text       string
	size       int64
	modifiedNS int64
}

type searchIndex struct {
	mu        sync.Mutex
	documents map[string]searchDocument
}

func newSearchIndex() *searchIndex {
	return &searchIndex{documents: map[string]searchDocument{}}
}

func (index *searchIndex) query(registry *conversations.Registry, projectsList []projects.Project, query string, limit int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) < 2 {
		return []SearchResult{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	items, listErr := registry.List()
	store, err := conversations.NewStore()
	if err != nil {
		return nil, err
	}
	stored, err := store.All()
	if err != nil {
		return nil, err
	}
	index.mu.Lock()
	defer index.mu.Unlock()
	current := make(map[string]bool, len(items))
	results := make([]SearchResult, 0)
	for _, conversation := range items {
		key := conversation.Key()
		if stored[key].Ignored {
			continue
		}
		current[key] = true
		document, ok := index.documents[key]
		info, statErr := os.Stat(conversation.Location)
		if statErr != nil {
			continue
		}
		if !ok || document.size != info.Size() || document.modifiedNS != info.ModTime().UnixNano() {
			transcript, loadErr := registry.Load(conversation)
			if loadErr != nil {
				delete(index.documents, key)
				continue
			}
			parts := make([]string, 0, len(transcript.Messages))
			for _, message := range transcript.Messages {
				if strings.TrimSpace(message.Content) != "" {
					parts = append(parts, message.Content)
				}
			}
			document = searchDocument{
				text:       strings.Join(parts, "\n"),
				size:       info.Size(),
				modifiedNS: info.ModTime().UnixNano(),
			}
			index.documents[key] = document
		}
		projectName := projectForPath(projectsList, conversation.Path)
		score, at := fuzzyTextMatch(document.text, query)
		if score > 0 {
			results = append(results, SearchResult{
				Conversation: conversations.Decorated{Conversation: conversation, Settings: stored[key]},
				Project:      projectName,
				Snippet:      searchSnippet(document.text, at, len(query)),
				Score:        score,
			})
		}
	}
	for key := range index.documents {
		if !current[key] {
			delete(index.documents, key)
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Conversation.UpdatedAt.After(results[j].Conversation.UpdatedAt)
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results, listErr
}

func projectForPath(projectsList []projects.Project, conversationPath string) string {
	conversationPath = filepath.Clean(conversationPath)
	bestName := ""
	bestLength := -1
	for _, project := range projectsList {
		root := filepath.Clean(project.Path)
		relative, err := filepath.Rel(root, conversationPath)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			continue
		}
		if len(root) > bestLength {
			bestName = project.DisplayName()
			bestLength = len(root)
		}
	}
	return bestName
}

func fuzzyTextMatch(text, query string) (int, int) {
	lowerText, lowerQuery := strings.ToLower(text), strings.ToLower(query)
	if at := strings.Index(lowerText, lowerQuery); at >= 0 {
		return 1000 - min(at, 900), at
	}
	terms := strings.Fields(lowerQuery)
	if len(terms) == 0 {
		return 0, 0
	}
	words := strings.FieldsFunc(lowerText, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_' && r != '-' })
	score := 0
	firstAt := -1
	searchFrom := 0
	for _, term := range terms {
		bestScore, bestWord, bestDistance := 0, "", int(^uint(0)>>1)
		termLength := utf8.RuneCountInString(term)
		limit := max(1, termLength/3)
		if termLength <= 2 {
			limit = 0
		}
		for _, word := range words {
			wordLength := utf8.RuneCountInString(word)
			// Skip long code blobs and encoded data before allocating the edit-distance matrix.
			if wordLength > termLength+limit || wordLength < termLength-limit {
				continue
			}
			distance := levenshtein(term, word)
			if distance <= limit && distance < bestDistance {
				bestWord = word
				bestDistance = distance
				bestScore = 300 - distance*40
			}
		}
		if bestScore == 0 {
			return 0, 0
		}
		score += bestScore
		if firstAt < 0 {
			if at := strings.Index(lowerText[searchFrom:], bestWord); at >= 0 {
				firstAt = searchFrom + at
				searchFrom = firstAt + len(bestWord)
			}
		}
	}
	return score, max(firstAt, 0)
}

func levenshtein(left, right string) int {
	a, b := []rune(left), []rune(right)
	if len(a) > len(b) {
		a, b = b, a
	}
	previous := make([]int, len(a)+1)
	for i := range previous {
		previous[i] = i
	}
	for row, rightRune := range b {
		current := make([]int, len(a)+1)
		current[0] = row + 1
		for column, leftRune := range a {
			cost := 0
			if leftRune != rightRune {
				cost = 1
			}
			current[column+1] = min(current[column]+1, previous[column+1]+1, previous[column]+cost)
		}
		previous = current
	}
	return previous[len(a)]
}

func searchSnippet(text string, at, matchLength int) string {
	const contextLength = 90
	if len(text) == 0 {
		return ""
	}
	start := max(0, at-contextLength)
	end := min(len(text), at+matchLength+contextLength)
	for start > 0 && text[start] != ' ' && text[start] != '\n' {
		start--
	}
	for end < len(text) && text[end] != ' ' && text[end] != '\n' {
		end++
	}
	snippet := strings.TrimSpace(text[start:end])
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(text) {
		snippet += "…"
	}
	return snippet
}
