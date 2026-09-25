package integration

import (
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"
)

func requireFailureTests(t *testing.T) {
	if os.Getenv("MIRA_FAILURE_TESTS") != "1" {
		t.Skip("set MIRA_FAILURE_TESTS=1 to run tests that stop and start services")
	}
}

func runCommand(t *testing.T, envKey, fallback string) {
	t.Helper()
	command := envOr(envKey, fallback)
	if output, err := exec.Command("sh", "-c", command).CombinedOutput(); err != nil {
		t.Fatalf("%s failed: %v\n%s", command, err, output)
	}
}

func TestFailureValkeyDownKeepsFastPathWorking(t *testing.T) {
	requireFailureTests(t)
	session := createSession(t)
	sendEvents(t, session, newEvent(session, "SESSION_START", nil))
	waitFor(t, 5*time.Second, "first event in postgres", func() bool {
		return countRows(t, "SELECT count(*) FROM events WHERE session_id = $1", session.ID) == 1
	})

	runCommand(t, "MIRA_STOP_VALKEY", "docker compose stop valkey")
	defer runCommand(t, "MIRA_START_VALKEY", "docker compose start valkey")

	status, result := sendEvents(t, session, newEvent(session, "PAGE_VIEW", nil))
	if status != http.StatusOK {
		t.Fatalf("with valkey down: status %d, result %v", status, result)
	}
	waitFor(t, 5*time.Second, "event stored while valkey was down", func() bool {
		return countRows(t, "SELECT count(*) FROM events WHERE session_id = $1", session.ID) == 2
	})
}

func TestFailureNatsDownEventsArriveAfterRestart(t *testing.T) {
	requireFailureTests(t)
	session := createSession(t)

	runCommand(t, "MIRA_STOP_NATS", "docker compose stop nats")
	status, result := sendEvents(t, session, newEvent(session, "SESSION_START", nil), newEvent(session, "PAGE_VIEW", nil))
	runCommand(t, "MIRA_START_NATS", "docker compose start nats")

	if status != http.StatusOK {
		t.Fatalf("with nats down: status %d, result %v", status, result)
	}
	waitFor(t, 20*time.Second, "buffered events delivered after nats restart", func() bool {
		return countRows(t, "SELECT count(*) FROM events WHERE session_id = $1", session.ID) == 2
	})
}
