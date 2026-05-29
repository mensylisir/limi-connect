// Package metrics provides Prometheus-style observability for limi-connect.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// MessagesReceived counts incoming messages from the transport platform.
	MessagesReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "limi_connect_messages_received_total",
		Help: "Total messages received from IM platform",
	}, []string{"platform"})

	// MessagesSent counts outgoing replies/cards.
	MessagesSent = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "limi_connect_messages_sent_total",
		Help: "Total messages sent to IM platform",
	}, []string{"platform"})

	// CommandsExecuted counts user commands processed.
	CommandsExecuted = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "limi_connect_commands_executed_total",
		Help: "Total user commands executed",
	}, []string{"platform"})

	// CommandsBlocked counts commands stopped by policy interceptor.
	CommandsBlocked = promauto.NewCounter(prometheus.CounterOpts{
		Name: "limi_connect_commands_blocked_total",
		Help: "Total commands blocked by policy",
	})

	// ApprovalsPending is a gauge of currently pending approval records.
	ApprovalsPending = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "limi_connect_approvals_pending",
		Help: "Number of pending approval requests",
	})

	// TransportErrors counts transport-level API errors.
	TransportErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "limi_connect_transport_errors_total",
		Help: "Total transport API errors",
	}, []string{"platform"})

	// ActiveSessions is a gauge of currently running sessions.
	ActiveSessions = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "limi_connect_active_sessions",
		Help: "Number of active sessions",
	})

	// CronJobs is a gauge of registered cron jobs.
	CronJobs = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "limi_connect_cron_jobs",
		Help: "Number of registered cron jobs",
	})

	// CronTriggers counts cron job executions.
	CronTriggers = promauto.NewCounter(prometheus.CounterOpts{
		Name: "limi_connect_cron_triggers_total",
		Help: "Total cron job triggers",
	})

	// HookFires counts lifecycle hook executions.
	HookFires = promauto.NewCounter(prometheus.CounterOpts{
		Name: "limi_connect_hook_fires_total",
		Help: "Total lifecycle hook executions",
	})

	// HookErrors counts failed hook executions.
	HookErrors = promauto.NewCounter(prometheus.CounterOpts{
		Name: "limi_connect_hook_errors_total",
		Help: "Total lifecycle hook execution failures",
	})

	// RateLimitDenied counts rate-limited requests.
	RateLimitDenied = promauto.NewCounter(prometheus.CounterOpts{
		Name: "limi_connect_rate_limit_denied_total",
		Help: "Total requests denied by rate limiter",
	})
)
