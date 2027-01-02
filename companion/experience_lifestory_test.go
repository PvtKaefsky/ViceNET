package main

import (
	"fmt"
	"testing"
	"time"
)

// A life story that began with something that has no theme is saved without its themes; read back after a restart,
// the next experience that has one must add it (it was written to a nil map, and the program stopped).
func TestLifeStoryWithoutThemesSurvivesRestart(t *testing.T) {
	n := exp254Person(t, "Life Story")
	id := fmt.Sprintf("ep-life-%d", exp254Seq.Add(1))
	now := time.Now()
	updateAutobiography(n.Key, ExperienceEpisode{ID: id + "-danger", Category: "danger", EndedAt: now}, ExperienceAppraisal{Significance: 0.6})
	flushExperienceState()
	resetExperienceRuntime() // a restart: the file is read again
	if a := autobiographicalStateFor(n.Key); len(a.PersonalMilestones) != 1 || len(a.RecurringThemes) != 0 {
		t.Fatalf("not the saved story: %+v", a)
	}
	updateAutobiography(n.Key, ExperienceEpisode{ID: id + "-follow", Category: "milestone", Subcategory: "follower_changed",
		Themes: []string{"loss", "independence"}, EndedAt: now}, ExperienceAppraisal{Significance: 0.4})
	a := autobiographicalStateFor(n.Key)
	if a.RecurringThemes["loss"] <= 0 || a.RecurringThemes["independence"] <= 0 {
		t.Fatalf("its themes weren't kept: %+v", a.RecurringThemes)
	}
	if len(a.PersonalMilestones) != 2 {
		t.Fatalf("milestones: %+v", a.PersonalMilestones)
	}
}
