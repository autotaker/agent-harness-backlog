package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

type basicFlowEpic struct {
	ID int64 `json:"id"`
}

type basicFlowBacklog struct {
	ID                         int64   `json:"id"`
	Status                     string  `json:"status"`
	Availability               *string `json:"availability"`
	UnsatisfiedDependencyCount int64   `json:"unsatisfied_dependency_count"`
	Version                    int64   `json:"version"`
}

type basicFlowEvent struct {
	Sequence       int64           `json:"sequence"`
	EventType      string          `json:"event_type"`
	PayloadVersion int             `json:"payload_version"`
	Payload        json.RawMessage `json:"payload"`
}

type basicFlowMutation struct {
	Backlog basicFlowBacklog `json:"backlog"`
	Events  []basicFlowEvent `json:"events"`
}

type basicFlowStartPayload struct {
	StartHead string `json:"start_head"`
}

type basicFlowEvidencePayload struct {
	Kind   string `json:"kind"`
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

type basicFlowEvidenceRecord struct {
	Kind   string `json:"kind"`
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

type basicFlowQueryEvent struct {
	BacklogID      int64  `json:"backlog_id"`
	Sequence       int64  `json:"sequence"`
	EventType      string `json:"event_type"`
	PayloadVersion int    `json:"payload_version"`
}

type basicFlowDoctorReport struct {
	Status string `json:"status"`
	Checks []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"checks"`
}

func TestCLIIntegrationBasicFlow(t *testing.T) {
	root := newCLIGitRepository(t)
	t.Chdir(root)
	database := filepath.Join(root, ".backlog", "backlog.db")

	if stdout := runBasicFlowCommand(t, database, "init"); stdout != database+"\n" {
		t.Fatalf("init output = %q, want %q", stdout, database+"\n")
	}

	var epic basicFlowEpic
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "epic", "create", "--title", "Basic flow", "--json"), &epic)
	if epic.ID < 1 {
		t.Fatalf("epic id = %d, want positive id", epic.ID)
	}
	epicID := basicFlowID("EP-", epic.ID)

	var firstCreate, secondCreate basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "create", "--epic", epicID, "--title", "first", "--assignee", "worker", "--actor", "worker", "--json"), &firstCreate)
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "create", "--epic", epicID, "--title", "second", "--assignee", "worker", "--actor", "worker", "--json"), &secondCreate)
	if firstCreate.Backlog.ID < 1 || secondCreate.Backlog.ID < 1 || firstCreate.Backlog.ID == secondCreate.Backlog.ID {
		t.Fatalf("created backlog ids = %d and %d, want distinct positive ids", firstCreate.Backlog.ID, secondCreate.Backlog.ID)
	}
	firstID := basicFlowID("BL-", firstCreate.Backlog.ID)
	secondID := basicFlowID("BL-", secondCreate.Backlog.ID)

	var dependencyMutation basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "dependency", "add", secondID, "--on", firstID, "--actor", "worker", "--json"), &dependencyMutation)
	if dependencyMutation.Backlog.Version != 2 || len(dependencyMutation.Events) != 1 || dependencyMutation.Events[0].EventType != "dependency_added" {
		t.Fatalf("dependency mutation = %#v, want one dependency_added event at version 2", dependencyMutation)
	}

	var actionable []basicFlowBacklog
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "list", "--actionable", "--json"), &actionable)
	if len(actionable) != 1 || actionable[0].ID != firstCreate.Backlog.ID || actionable[0].Availability == nil || *actionable[0].Availability != "actionable" {
		t.Fatalf("actionable list = %#v, want only first backlog", actionable)
	}

	var blocked []basicFlowBacklog
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "list", "--blocked", "--json"), &blocked)
	if len(blocked) != 1 || blocked[0].ID != secondCreate.Backlog.ID || blocked[0].Availability == nil || *blocked[0].Availability != "blocked" || blocked[0].UnsatisfiedDependencyCount != 1 {
		t.Fatalf("blocked list = %#v, want second backlog with one unsatisfied dependency", blocked)
	}

	startHead := cliGitOutput(t, root, "rev-parse", "HEAD")
	var firstStart basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "start", firstID, "--actor", "worker", "--json"), &firstStart)
	if firstStart.Backlog.Status != "in_progress" || firstStart.Backlog.Version != 2 || len(firstStart.Events) != 1 || firstStart.Events[0].EventType != "status_changed" || firstStart.Events[0].PayloadVersion != 2 {
		t.Fatalf("first start = %#v, want in_progress with one status_changed v2 event", firstStart)
	}
	var firstStartPayload basicFlowStartPayload
	decodeBasicFlowJSON(t, string(firstStart.Events[0].Payload), &firstStartPayload)
	if firstStartPayload.StartHead != startHead {
		t.Fatalf("first start_head = %q, want current HEAD %q", firstStartPayload.StartHead, startHead)
	}

	var commentMutation basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "comment", firstID, "progress recorded", "--kind", "progress", "--actor", "worker", "--json"), &commentMutation)
	if commentMutation.Backlog.Version != 3 || len(commentMutation.Events) != 1 || commentMutation.Events[0].EventType != "commented" || commentMutation.Events[0].PayloadVersion != 1 {
		t.Fatalf("comment mutation = %#v, want commented event at version 3", commentMutation)
	}

	stateBeforeReject := runBasicFlowCommand(t, database, "show", firstID, "--json")
	eventsBeforeReject := runBasicFlowCommand(t, database, "events", "--backlog", firstID, "--json")
	stdout, stderr, err := runCLIForTest([]string{"--db", database, "complete", firstID, "--actor", "worker", "--json"})
	assertExitCode(t, err, 5)
	if stdout != "" || stderr != "" {
		t.Fatalf("rejected complete output = stdout %q stderr %q, want both empty", stdout, stderr)
	}
	if stateAfter := runBasicFlowCommand(t, database, "show", firstID, "--json"); stateAfter != stateBeforeReject {
		t.Fatalf("rejected complete changed state: before=%q after=%q", stateBeforeReject, stateAfter)
	}
	if eventsAfter := runBasicFlowCommand(t, database, "events", "--backlog", firstID, "--json"); eventsAfter != eventsBeforeReject {
		t.Fatalf("rejected complete changed events: before=%q after=%q", eventsBeforeReject, eventsAfter)
	}

	writeCLIFile(t, root, "flow.txt", "flow\n")
	cliGitOutput(t, root, "add", "flow.txt")
	cliGitOutput(t, root, "commit", "-m", "flow")
	commitHash := cliGitOutput(t, root, "rev-parse", "HEAD")
	var firstEvidence basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "evidence", "add", firstID, "--commit", commitHash, "--actor", "root", "--json"), &firstEvidence)
	if firstEvidence.Backlog.Status != "in_progress" || firstEvidence.Backlog.Version != 4 || len(firstEvidence.Events) != 1 || firstEvidence.Events[0].EventType != "completion_evidence_recorded" || firstEvidence.Events[0].PayloadVersion != 1 {
		t.Fatalf("first evidence = %#v, want completion_evidence_recorded at version 4", firstEvidence)
	}
	var commitEvidencePayload basicFlowEvidencePayload
	decodeBasicFlowJSON(t, string(firstEvidence.Events[0].Payload), &commitEvidencePayload)
	if commitEvidencePayload.Kind != "commit" || commitEvidencePayload.Commit != commitHash {
		t.Fatalf("commit evidence payload = %#v, want commit %q", commitEvidencePayload, commitHash)
	}
	var listedCommitEvidence []basicFlowEvidenceRecord
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "evidence", "list", firstID, "--json"), &listedCommitEvidence)
	if len(listedCommitEvidence) != 1 || listedCommitEvidence[0].Kind != "commit" || listedCommitEvidence[0].Commit != commitHash {
		t.Fatalf("commit evidence list = %#v, want one record for %q", listedCommitEvidence, commitHash)
	}

	var firstComplete basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "complete", firstID, "--actor", "worker", "--json"), &firstComplete)
	if firstComplete.Backlog.Status != "done" || firstComplete.Backlog.Version != 5 || len(firstComplete.Events) != 1 || firstComplete.Events[0].EventType != "status_changed" || firstComplete.Events[0].PayloadVersion != 1 {
		t.Fatalf("first complete = %#v, want done with status_changed v1 event", firstComplete)
	}

	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "list", "--actionable", "--json"), &actionable)
	if len(actionable) != 1 || actionable[0].ID != secondCreate.Backlog.ID || actionable[0].Availability == nil || *actionable[0].Availability != "actionable" {
		t.Fatalf("actionable list after first complete = %#v, want only second backlog", actionable)
	}
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "list", "--blocked", "--json"), &blocked)
	if len(blocked) != 0 {
		t.Fatalf("blocked list after first complete = %#v, want empty", blocked)
	}

	var secondStart basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "start", secondID, "--actor", "worker", "--json"), &secondStart)
	if secondStart.Backlog.Status != "in_progress" || secondStart.Backlog.Version != 3 || len(secondStart.Events) != 1 || secondStart.Events[0].EventType != "status_changed" || secondStart.Events[0].PayloadVersion != 2 {
		t.Fatalf("second start = %#v, want in_progress with status_changed v2 event", secondStart)
	}
	var secondStartPayload basicFlowStartPayload
	decodeBasicFlowJSON(t, string(secondStart.Events[0].Payload), &secondStartPayload)
	if secondStartPayload.StartHead != commitHash {
		t.Fatalf("second start_head = %q, want current HEAD %q", secondStartPayload.StartHead, commitHash)
	}

	var noneEvidence basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "evidence", "none", secondID, "--reason", "read_only", "--actor", "worker", "--json"), &noneEvidence)
	if noneEvidence.Backlog.Status != "in_progress" || noneEvidence.Backlog.Version != 4 || len(noneEvidence.Events) != 1 || noneEvidence.Events[0].EventType != "completion_evidence_recorded" || noneEvidence.Events[0].PayloadVersion != 1 {
		t.Fatalf("none evidence = %#v, want completion_evidence_recorded at version 4", noneEvidence)
	}
	var noneEvidencePayload basicFlowEvidencePayload
	decodeBasicFlowJSON(t, string(noneEvidence.Events[0].Payload), &noneEvidencePayload)
	if noneEvidencePayload.Kind != "none" || noneEvidencePayload.Reason != "read_only" {
		t.Fatalf("none evidence payload = %#v, want read_only none evidence", noneEvidencePayload)
	}
	var listedNoneEvidence []basicFlowEvidenceRecord
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "evidence", "list", secondID, "--json"), &listedNoneEvidence)
	if len(listedNoneEvidence) != 1 || listedNoneEvidence[0].Kind != "none" || listedNoneEvidence[0].Reason != "read_only" {
		t.Fatalf("none evidence list = %#v, want one read_only record", listedNoneEvidence)
	}

	var secondComplete basicFlowMutation
	decodeBasicFlowJSON(t, runBasicFlowCommand(t, database, "complete", secondID, "--actor", "worker", "--json"), &secondComplete)
	if secondComplete.Backlog.Status != "done" || secondComplete.Backlog.Version != 5 || len(secondComplete.Events) != 1 || secondComplete.Events[0].EventType != "status_changed" || secondComplete.Events[0].PayloadVersion != 1 {
		t.Fatalf("second complete = %#v, want done with status_changed v1 event", secondComplete)
	}

	querySQL := "SELECT backlog_id, sequence, event_type, payload_version FROM v_backlog_events ORDER BY backlog_id, sequence"
	queryOutput := runBasicFlowCommand(t, database, "query", "--json", querySQL)
	var queryEvents []basicFlowQueryEvent
	decodeBasicFlowJSON(t, queryOutput, &queryEvents)
	wantEvents := map[int64][]basicFlowQueryEvent{
		firstCreate.Backlog.ID: basicFlowEventRows(firstCreate.Backlog.ID,
			basicFlowQueryEvent{Sequence: 1, EventType: "created", PayloadVersion: 1},
			basicFlowQueryEvent{Sequence: 2, EventType: "status_changed", PayloadVersion: 2},
			basicFlowQueryEvent{Sequence: 3, EventType: "commented", PayloadVersion: 1},
			basicFlowQueryEvent{Sequence: 4, EventType: "completion_evidence_recorded", PayloadVersion: 1},
			basicFlowQueryEvent{Sequence: 5, EventType: "status_changed", PayloadVersion: 1},
		),
		secondCreate.Backlog.ID: basicFlowEventRows(secondCreate.Backlog.ID,
			basicFlowQueryEvent{Sequence: 1, EventType: "created", PayloadVersion: 1},
			basicFlowQueryEvent{Sequence: 2, EventType: "dependency_added", PayloadVersion: 1},
			basicFlowQueryEvent{Sequence: 3, EventType: "status_changed", PayloadVersion: 2},
			basicFlowQueryEvent{Sequence: 4, EventType: "completion_evidence_recorded", PayloadVersion: 1},
			basicFlowQueryEvent{Sequence: 5, EventType: "status_changed", PayloadVersion: 1},
		),
	}
	if len(queryEvents) != 10 {
		t.Fatalf("query returned %d events, want 10: %#v", len(queryEvents), queryEvents)
	}
	actualEvents := make(map[int64][]basicFlowQueryEvent, len(wantEvents))
	for _, event := range queryEvents {
		actualEvents[event.BacklogID] = append(actualEvents[event.BacklogID], event)
	}
	if !reflect.DeepEqual(actualEvents, wantEvents) {
		t.Fatalf("query events = %#v, want %#v", actualEvents, wantEvents)
	}

	doctorOutput := runBasicFlowCommand(t, database, "doctor", "--json")
	var doctor basicFlowDoctorReport
	decodeBasicFlowJSON(t, doctorOutput, &doctor)
	if doctor.Status != "pass" || len(doctor.Checks) != 10 {
		t.Fatalf("doctor = %#v, want pass with ten checks", doctor)
	}
	for _, check := range doctor.Checks {
		if check.Status != "pass" {
			t.Fatalf("doctor check %q = %q, want pass", check.ID, check.Status)
		}
	}
	if afterDoctorQuery := runBasicFlowCommand(t, database, "query", "--json", querySQL); afterDoctorQuery != queryOutput {
		t.Fatalf("doctor changed query result: before=%q after=%q", queryOutput, afterDoctorQuery)
	}

	serveQueryBefore := runBasicFlowCommand(t, database, "query", "--json", querySQL)
	binary := buildAcceptanceBinary(t)
	address := reserveBasicFlowAddress(t)
	server := startBasicFlowServer(t, binary, root, database, address)
	stopped := false
	defer func() {
		if !stopped {
			server.stop(t)
		}
	}()

	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: time.Second}
	healthBody := basicFlowHTTPBody(t, client, http.MethodGet, "http://"+address+"/healthz")
	if healthBody != `{"status":"ok"}`+"\n" {
		t.Fatalf("health response = %q, want ok JSON", healthBody)
	}
	indexBody := basicFlowHTTPBody(t, client, http.MethodGet, "http://"+address+"/")
	if !strings.Contains(indexBody, "first") || !strings.Contains(indexBody, "second") {
		t.Fatalf("serve index omitted flow data: %q", indexBody)
	}
	detailBody := basicFlowHTTPBody(t, client, http.MethodGet, "http://"+address+"/backlogs/"+strconv.FormatInt(firstCreate.Backlog.ID, 10))
	if !strings.Contains(detailBody, "first") || !strings.Contains(detailBody, "Start HEAD") || !strings.Contains(detailBody, commitHash) {
		t.Fatalf("serve detail omitted evidence data: %q", detailBody)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		request, err := http.NewRequest(method, "http://"+address+"/", nil)
		if err != nil {
			t.Fatalf("new %s request: %v", method, err)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatalf("%s serve request: %v", method, err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("%s serve response = status %d allow %q, want 405 and GET, HEAD", method, response.StatusCode, response.Header.Get("Allow"))
		}
	}

	server.stop(t)
	stopped = true
	if server.stdout.String() != "" {
		t.Fatalf("serve stdout = %q, want empty", server.stdout.String())
	}
	if !strings.Contains(server.stderr.String(), "listening on http://"+address+"\n") {
		t.Fatalf("serve stderr = %q, want listening diagnostic", server.stderr.String())
	}
	if afterServeQuery := runBasicFlowCommand(t, database, "query", "--json", querySQL); afterServeQuery != serveQueryBefore {
		t.Fatalf("serve changed query result: before=%q after=%q", serveQueryBefore, afterServeQuery)
	}
}

func runBasicFlowCommand(t *testing.T, database string, args ...string) string {
	t.Helper()
	commandArgs := append([]string{"--db", database}, args...)
	stdout, stderr, err := runCLIForTest(commandArgs)
	if err != nil || stderr != "" {
		t.Fatalf("Run(%v) = stdout %q stderr %q err %v", commandArgs, stdout, stderr, err)
	}
	return stdout
}

func decodeBasicFlowJSON(t *testing.T, input string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(input), target); err != nil {
		t.Fatalf("decode JSON %q: %v", input, err)
	}
}

func basicFlowID(prefix string, id int64) string {
	return prefix + strconv.FormatInt(id, 10)
}

func basicFlowEventRows(backlogID int64, events ...basicFlowQueryEvent) []basicFlowQueryEvent {
	for index := range events {
		events[index].BacklogID = backlogID
	}
	return events
}

func reserveBasicFlowAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve serve address: %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close reserved serve address: %v", err)
	}
	return address
}

type basicFlowServer struct {
	command *exec.Cmd
	stdout  *bytes.Buffer
	stderr  *bytes.Buffer
	wait    <-chan error
}

func startBasicFlowServer(t *testing.T, binary, root, database, address string) *basicFlowServer {
	t.Helper()
	command := exec.Command(binary, "--db", database, "serve", "--addr", address)
	command.Dir = root
	command.Env = acceptanceEnvironment("BACKLOG_DB=", "BACKLOG_ACTOR=")
	server := &basicFlowServer{command: command, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	command.Stdout = server.stdout
	command.Stderr = server.stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start serve: %v", err)
	}
	wait := make(chan error, 1)
	server.wait = wait
	go func() {
		wait <- command.Wait()
	}()

	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(10 * time.Second)
	for {
		select {
		case err := <-wait:
			t.Fatalf("serve exited before health check: %v; stderr=%q", err, server.stderr.String())
		default:
		}
		response, err := client.Get("http://" + address + "/healthz")
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return server
			}
		}
		if time.Now().After(deadline) {
			server.stop(t)
			t.Fatalf("serve did not pass health check within 10s: last error=%v stderr=%q", err, server.stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *basicFlowServer) stop(t *testing.T) {
	t.Helper()
	if s == nil || s.command == nil || s.command.Process == nil {
		return
	}
	if err := s.command.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("interrupt serve: %v", err)
	}
	select {
	case <-s.wait:
		return
	case <-time.After(5 * time.Second):
		_ = s.command.Process.Kill()
		select {
		case <-s.wait:
		default:
		}
		t.Fatalf("serve did not stop within 5s")
	}
}

func basicFlowHTTPBody(t *testing.T, client *http.Client, method, target string) string {
	t.Helper()
	request, err := http.NewRequest(method, target, nil)
	if err != nil {
		t.Fatalf("new %s request %s: %v", method, target, err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s request %s: %v", method, target, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s response %s: %v", method, target, err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s response %s status = %d, want 200; body=%q", method, target, response.StatusCode, body)
	}
	return string(body)
}
