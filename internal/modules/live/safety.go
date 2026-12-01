package live

import (
	"sort"
	"strings"
	"time"
)

// SafetyPolicy is stored with the immutable live policy. Missing historical
// fields resolve to these versioned defaults, never to an implicit bypass.
type SafetyPolicy struct {
	Lock  LockPolicy       `json:"lock"`
	Audio MediaRequirement `json:"audio"`
	Video MediaRequirement `json:"video"`
}
type LockPolicy struct {
	OrdinaryOwner     bool `json:"ordinary_owner"`
	AgencyHost        bool `json:"agency_host"`
	GlobalModerator   bool `json:"global_moderator"`
	AgencyGrantBypass bool `json:"agency_grant_bypass"`
}
type MediaRequirement struct {
	Required     bool   `json:"required"`
	GraceSeconds int    `json:"grace_seconds"`
	Action       string `json:"action"`
}

func DefaultSafety() SafetyPolicy {
	return SafetyPolicy{Lock: LockPolicy{OrdinaryOwner: true, GlobalModerator: true}, Audio: MediaRequirement{Required: true, GraceSeconds: 30, Action: "warn"}, Video: MediaRequirement{Required: true, GraceSeconds: 30, Action: "warn"}}
}
func (p *SafetyPolicy) Effective() SafetyPolicy {
	if p == nil {
		return DefaultSafety()
	}
	return *p
}
func (p SafetyPolicy) Valid() bool {
	for _, r := range []MediaRequirement{p.Audio, p.Video} {
		if r.GraceSeconds < 0 || r.GraceSeconds > 300 || r.Action != "warn" && r.Action != "remove_participant" {
			return false
		}
	}
	return true
}
func (p LockPolicy) CanChange(own, agency, global bool) bool {
	if agency && !p.AgencyHost && !(p.AgencyGrantBypass && global && p.GlobalModerator) {
		return false
	}
	return own && (!agency && p.OrdinaryOwner || agency && p.AgencyHost) || global && p.GlobalModerator
}
func (p SafetyPolicy) Requirement(classification string) MediaRequirement {
	if classification == "audio_host" {
		return p.Audio
	}
	return p.Video
}

// MediaEvidenceWindow is a hard ceiling between corroborating provider reads.
// Missing/delayed observations earn no duration; grace never awards minutes.
const MediaEvidenceWindow = 30 * time.Second

type Track struct {
	ID     string
	Source string
	Muted  bool
}

func MediaSignature(required bool, classification string, tracks []Track) string {
	if !required {
		return "presence"
	}
	source := "microphone"
	if classification == "video_host" {
		source = "camera"
	}
	ids := []string{}
	for _, t := range tracks {
		if t.Source == source && !t.Muted && Text(t.ID, 128) {
			ids = append(ids, t.ID)
		}
	}
	sort.Strings(ids)
	signature := strings.Join(ids, ",")
	if len(signature) > 8192 {
		return ""
	}
	return signature
}

// ConfirmedWindow uses two matching trusted observations. It does not infer
// human speech/content, fill missed observations, or credit the grace period.
func ConfirmedWindow(previous, current time.Time, previousSignature, signature string) bool {
	return signature != "" && signature == previousSignature && current.After(previous) && current.Sub(previous) <= MediaEvidenceWindow
}
func GraceExpired(since, now time.Time, requirement MediaRequirement) bool {
	return !since.IsZero() && !now.Before(since.Add(time.Duration(requirement.GraceSeconds)*time.Second))
}

// QualifyingMediaWindow never turns two endpoint observations into proof of
// uninterrupted required media. The stock LiveKit adapter has no continuous
// mute/unmute evidence and therefore cannot award these intervals.
func QualifyingMediaWindow(required, continuous bool, previous, current time.Time, previousSignature, signature string) bool {
	return (!required || continuous) && ConfirmedWindow(previous, current, previousSignature, signature)
}
