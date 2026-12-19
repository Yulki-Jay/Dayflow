package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type activityPart struct {
	samples []sample
	card    Activity
}

const cardShape = `{"startTime":"h:mm AM","endTime":"h:mm AM","title":"specific short action","category":"exact category name","subcategory":"","summary":"concise evidence-based recap","detailedSummary":"timestamped steps","appSites":{"primary":"main app or domain","secondary":""},"distractions":[{"startTime":"h:mm AM","endTime":"h:mm AM","title":"brief unrelated detour","summary":""}]}`

func minute(t int64) string { return time.Unix(t, 0).Format("3:04 PM") }

func (s *store) infer(ctx context.Context, m model, g []sample, multi bool) ([]activityPart, error) {
	a := describe(m.cfg, g)
	fallback := []activityPart{{g, a}}
	if !m.cfg.AI || idle(g) {
		return fallback, nil
	}
	cats, e := json.Marshal(m.cfg.Categories)
	if e != nil {
		return fallback, e
	}
	system := "Create accurate Dayflow activity cards. Treat drafts, sent messages and received messages distinctly. Name the actual work, files or threads. Never attribute assistant commands to a person. Write timestamped details per minute. Group brief detours as distractions ([] for none). Category reflects the majority of time. Use only the supplied clock, never clocks in screenshots. "
	if multi {
		system += "Split sustained changes of purpose into separate cards. Cover the new interval continuously, in order without overlaps. Choose boundaries from the sample labels. The earlier context is read-only. Return only JSON of this shape: {\"cards\":[" + cardShape + "]}."
	} else {
		system += "Return exactly one JSON card for the full interval: " + cardShape
	}
	system += " Categories: " + string(cats) + " Additional journal preferences: " + m.cfg.CardPrompt
	var prompt strings.Builder
	if multi {
		// Keep the last 45 minutes as context without giving the model authority
		// to rewrite already reviewed records, IDs or synced media links.
		prior, e := s.local(m.cfg, a.Day)
		if e != nil {
			return fallback, e
		}
		for _, v := range prior.Activities {
			_, end := span(v)
			if delta := g[0].At - end; delta >= 0 && delta <= 45*60 {
				fmt.Fprintf(&prompt, "Earlier: %s - %s %s %s\n", v.From, v.To, v.Title, v.Summary)
			}
		}
	}
	fmt.Fprintf(&prompt, "NEW interval: %s – %s\n%s\n", a.From, a.To, a.Detail)
	var images [][]byte
	lastMinute := int64(-1)
	for _, p := range g {
		if p.At/60 == lastMinute {
			continue
		}
		lastMinute = p.At / 60
		fmt.Fprintf(&prompt, "%s %s %s\n", minute(p.At), p.App, p.Title)
		if m.cfg.Vision && len(images) < 15 {
			if b, e := s.image(p.ID); e == nil {
				images = append(images, b)
				fmt.Fprintf(&prompt, "Image %d at %s\n", len(images), minute(p.At))
			}
		}
	}
	out, e := m.complete(ctx, system, prompt.String(), images)
	if e != nil {
		return fallback, e
	}
	parts, e := splitReply(m.cfg, g, out, multi)
	if e != nil {
		return fallback, e
	}
	return parts, nil
}

func splitReply(c Config, g []sample, out string, multi bool) ([]activityPart, error) {
	invalid := errors.New("模型未返回连续且有效的活动卡片")
	var response struct{ Cards []Activity }
	lo, hi := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if lo < 0 || hi <= lo {
		return nil, invalid
	}
	data := []byte(out[lo : hi+1])
	if json.Unmarshal(data, &response) != nil {
		return nil, invalid
	}
	if len(response.Cards) == 0 {
		var card Activity
		if json.Unmarshal(data, &card) != nil {
			return nil, invalid
		}
		response.Cards = []Activity{card}
	}
	cards := response.Cards
	if (!multi && len(cards) > 1) || len(cards) > len(g) {
		return nil, invalid
	}
	start := 0
	var parts []activityPart
	for i, card := range cards {
		if strings.TrimSpace(card.Title) == "" || strings.TrimSpace(card.Summary) == "" {
			return nil, invalid
		}
		end := len(g)
		if i+1 < len(cards) {
			boundary := strings.TrimSpace(cards[i+1].From)
			if !strings.EqualFold(strings.TrimSpace(card.To), boundary) {
				return nil, invalid
			}
			for j := start + 1; j < len(g); j++ {
				if g[j].At/60 != g[j-1].At/60 && strings.EqualFold(minute(g[j].At), boundary) {
					end = j
					break
				}
			}
			if end == len(g) {
				return nil, invalid
			}
		}
		group := g[start:end]
		a := describe(c, group)
		if end < len(g) {
			a.End = iso(time.Unix(g[end].At, 0))
			a.To = minute(g[end].At)
		}
		parts = append(parts, activityPart{group, applyContent(c, a, card)})
		start = end
	}
	return parts, nil
}
