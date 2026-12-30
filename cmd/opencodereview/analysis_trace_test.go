// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/alibaba/open-code-review/internal/behaviortask"
	"github.com/alibaba/open-code-review/internal/telemetry"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestAnalysisRunGroupsItsWorkUnderOneSpan(t *testing.T) {
	t.Setenv("OCR_ENABLE_TELEMETRY", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	telemetry.Init(context.Background())
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() {
		_ = telemetry.Shutdown(context.Background())
		otel.SetTracerProvider(previous)
	})

	failure := errors.New("provider response fixture")
	execution := &analysisExecution{initialize: func(ctx context.Context) error {
		_, child := telemetry.StartSpan(ctx, "analysis.child")
		child.End()
		return failure
	}}
	if _, err := execution.run(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("run must return the initialization error, got %v", err)
	}

	spans := map[string]sdktrace.ReadOnlySpan{}
	for _, span := range recorder.Ended() {
		spans[span.Name()] = span
	}
	run, child := spans["analysis.run"], spans["analysis.child"]
	if run == nil || child == nil {
		t.Fatalf("expected analysis.run and its child span, got %v", spans)
	}
	if child.Parent().SpanID() != run.SpanContext().SpanID() {
		t.Error("work started by the analysis must be a child of analysis.run")
	}
	if got, want := run.Status().Description, behaviortask.FailureSummary(failure); got != want {
		t.Errorf("analysis.run status = %q, want the failure summary %q", got, want)
	}
}
