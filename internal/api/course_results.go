package api

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"skilltree-go/internal/curriculum"
)

const (
	passed              = "PASSED"
	failed              = "FAILED"
	environmentBlocked  = "ENVIRONMENT_BLOCKED"
	prerequisiteBlocked = "PREREQUISITE_BLOCKED"
	notRun              = "NOT_RUN"
)

var rulePoints = [...]int{4, 3, 3}
var attemptIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type nodeResult struct {
	Status   string `json:"status"`
	Evidence string `json:"evidence"`
}

type assessmentReport struct {
	Source      string       `json:"source"`
	RuleVersion string       `json:"ruleVersion"`
	Nodes       []nodeResult `json:"nodes"`
	Score       *int         `json:"score"`
	Confirmed   int          `json:"confirmed"`
	Pending     int          `json:"pending"`
	Regression  string       `json:"regression,omitempty"`
	Environment string       `json:"environment,omitempty"`
}

func buildReport(spec curriculum.Assessment, source string, nodes []nodeResult, regression, environment string) (assessmentReport, error) {
	rep := assessmentReport{Source: source, RuleVersion: spec.Version, Nodes: nodes, Regression: strings.TrimSpace(regression), Environment: strings.TrimSpace(environment)}
	if len(nodes) != len(rulePoints) || !shortText(rep.Regression, 800) || !shortText(rep.Environment, 160) {
		return rep, fmt.Errorf("验收报告格式不正确")
	}
	for i := range rep.Nodes {
		result := &rep.Nodes[i]
		result.Evidence = strings.TrimSpace(result.Evidence)
		if !shortText(result.Evidence, 700) {
			return rep, fmt.Errorf("验收说明过长")
		}
		switch result.Status {
		case passed:
			rep.Confirmed += rulePoints[i]
		case failed:
		case environmentBlocked, prerequisiteBlocked, notRun:
			rep.Pending += rulePoints[i]
		default:
			return rep, fmt.Errorf("未知验收状态")
		}
	}
	if rep.Pending == 0 {
		rep.Score = &rep.Confirmed
	}
	return rep, nil
}

func shortText(value string, max int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && !strings.ContainsRune(value, 0)
}

func pendingReport(spec curriculum.Assessment, source, state, message string) assessmentReport {
	rep, _ := buildReport(spec, source, []nodeResult{{state, message}, {state, message}, {state, message}}, "", "")
	return rep
}

func readJSON(w http.ResponseWriter, r *http.Request, out any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("unexpected JSON data")
	}
	return nil
}

func matchingSecret(secret, provided string) bool {
	return len(secret) >= 32 && subtle.ConstantTimeCompare([]byte(secret), []byte(provided)) == 1
}
