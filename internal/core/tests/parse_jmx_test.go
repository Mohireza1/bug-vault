package tests

import "testing"

func TestParseJMeter(t *testing.T) {
	jmx := `<?xml version="1.0" encoding="UTF-8"?>
<jmeterTestPlan version="1.2" properties="5.0">
  <hashTree>
    <TestPlan testname="API Load Plan"/>
    <hashTree>
      <ThreadGroup testname="Checkout Spike" enabled="true">
        <stringProp name="ThreadGroup.num_threads">50</stringProp>
        <stringProp name="ThreadGroup.ramp_time">10</stringProp>
        <boolProp name="ThreadGroup.scheduler">true</boolProp>
        <stringProp name="ThreadGroup.duration">120</stringProp>
        <elementProp name="ThreadGroup.main_controller">
          <stringProp name="LoopController.loops">-1</stringProp>
        </elementProp>
      </ThreadGroup>
      <hashTree>
        <HTTPSamplerProxy testname="Create Order" enabled="true">
          <stringProp name="HTTPSampler.protocol">https</stringProp>
          <stringProp name="HTTPSampler.domain">api.example.com</stringProp>
          <stringProp name="HTTPSampler.port">8443</stringProp>
          <stringProp name="HTTPSampler.path">/v1/orders</stringProp>
          <stringProp name="HTTPSampler.method">POST</stringProp>
        </HTTPSamplerProxy>
        <hashTree/>
        <HTTPSamplerProxy testname="Health Check" enabled="false">
          <stringProp name="HTTPSampler.path">/health</stringProp>
          <stringProp name="HTTPSampler.method">GET</stringProp>
        </HTTPSamplerProxy>
        <hashTree/>
      </hashTree>
    </hashTree>
  </hashTree>
</jmeterTestPlan>`

	report := Parse("perf/checkout.jmx", jmx)
	if report.Language != "jmx" {
		t.Fatalf("expected language jmx, got %q", report.Language)
	}
	if report.Total != 2 || report.Skipped != 1 {
		t.Fatalf("unexpected totals: total=%d skipped=%d", report.Total, report.Skipped)
	}
	if len(report.Suites) != 1 {
		t.Fatalf("expected 1 thread group suite, got %d", len(report.Suites))
	}
	s := report.Suites[0]
	if s.Name != "Checkout Spike · 50 users, 10s ramp, infinite loops, 120s duration" {
		t.Fatalf("unexpected suite name: %q", s.Name)
	}
	first := s.Tests[0]
	if first.Title != "Create Order" || first.Description != "POST https://api.example.com:8443/v1/orders" {
		t.Fatalf("unexpected first sampler: %+v", first)
	}
	if s.Tests[1].State != StateSkipped {
		t.Fatalf("expected disabled sampler to be skipped, got %q", s.Tests[1].State)
	}
}
