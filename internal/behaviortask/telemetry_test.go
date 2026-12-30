// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/telemetry"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestAnalysisToolCallsAreTraced(test *testing.T) {
	test.Setenv("OCR_ENABLE_TELEMETRY", "1")
	test.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	test.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	telemetry.Init(context.Background())
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	test.Cleanup(func() {
		_ = telemetry.Shutdown(context.Background())
		otel.SetTracerProvider(previous)
	})

	runner := newTestRunner(test, fixture(test), nil, nil)
	for _, arguments := range []string{
		`{"side":"new","file_path":"main.go","start_line":1,"end_line":2}`,
		`{"file_path":"missing.go"}`,
		`{"file_path":`,
	} {
		call := response("file_read", arguments).ToolCalls()[0]
		runner.executeTool(test.Context(), "fixture", call, nil, "")
	}

	var statuses, failures []string
	for _, span := range recorder.Ended() {
		if span.Name() != "tool.execute.file_read" {
			continue
		}
		for _, attribute := range span.Attributes() {
			if attribute.Key == "tool.status" {
				statuses = append(statuses, attribute.Value.AsString())
			}
		}
		if description := span.Status().Description; description != "" {
			failures = append(failures, description)
		}
	}
	if strings.Join(statuses, ",") != "ok,error,error" {
		test.Fatalf("tool.status per call = %v, want ok,error,error", statuses)
	}
	if strings.Join(failures, "|") != "obs-000002: unavailable|analysis tool request failed" {
		test.Fatalf("span errors must carry only the generic failure, got %q", failures)
	}
}
