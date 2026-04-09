package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	webCmd := flag.NewFlagSet("web", flag.ExitOnError)
	webPort := webCmd.Int("port", 8080, "port for web server")

	runCmd := flag.NewFlagSet("run", flag.ExitOnError)
	runConfig := runCmd.String("config", "", "path to JSON config file")
	runScript := runCmd.String("script", "", "path to DSL script file (.lt)")
	runExplain := runCmd.Bool("explain", false, "dry-run: explain what the script would do")
	runOutput := runCmd.String("output", "report.html", "path to output report file")
	runFormat := runCmd.String("format", "html", "output format: html or json")

	if len(os.Args) < 2 {
		startWebServer(defaultWebPort)
		return
	}

	switch os.Args[1] {
	case "web":
		webCmd.Parse(os.Args[2:])
		startWebServer(*webPort)
	case "mcp":
		startMCPServer()
	case "run":
		runCmd.Parse(os.Args[2:])
		if *runScript != "" && *runExplain {
			explainFromScript(*runScript)
		} else if *runScript != "" {
			executeFromScript(*runScript, *runOutput, *runFormat)
		} else {
			executeFromFile(*runConfig, *runOutput, *runFormat)
		}
	default:
		printUsage()
		os.Exit(1)
	}
}

const defaultWebPort = 8080

func startMCPServer() {
	server := NewMCPServer(os.Stdin, os.Stdout)
	server.Run()
}

func printUsage() {
	fmt.Println("Usage: loadtester [command] [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  (none)  Start the web UI on port 8080 (default)")
	fmt.Println("  web     Start the web UI with options")
	fmt.Println("  mcp     Start the MCP server (for AI agent integration)")
	fmt.Println("  run     Execute a load test from a config file or script")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  loadtester                                          # web UI on :8080")
	fmt.Println("  loadtester web -port 9090                           # web UI on :9090")
	fmt.Println("  loadtester run -script test.lt -output report.html")
	fmt.Println("  loadtester run -config test.json")
	fmt.Println()
	fmt.Println("Documentation: http://localhost:8080/docs")
}

func startWebServer(port int) {
	store := NewConfigStore("./configs")
	handler := NewWebHandler(store)
	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Load Tester running at http://localhost%s\n", addr)
	fmt.Printf("Documentation at http://localhost%s/docs\n", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}

func explainFromScript(scriptPath string) {
	data, err := os.ReadFile(scriptPath)
	if err != nil {
		fmt.Printf("Error reading script file: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(ExplainDSL(string(data)))
}

func executeFromScript(scriptPath, outputPath, format string) {
	data, err := os.ReadFile(scriptPath)
	if err != nil {
		fmt.Printf("Error reading script file: %v\n", err)
		os.Exit(1)
	}

	config, err := CompileDSL(string(data))
	if err != nil {
		fmt.Printf("Error compiling DSL script: %v\n", err)
		os.Exit(1)
	}

	if err := ValidateTestConfig(config); err != nil {
		fmt.Printf("Validation error: %v\n", err)
		os.Exit(1)
	}

	executeConfig(config, outputPath, format)
}

func executeFromFile(configPath, outputPath, format string) {
	if configPath == "" {
		fmt.Println("Error: -config flag is required")
		os.Exit(1)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		fmt.Printf("Error reading config file: %v\n", err)
		os.Exit(1)
	}

	config, err := ParseTestConfig(data)
	if err != nil {
		fmt.Printf("Error parsing config: %v\n", err)
		os.Exit(1)
	}

	if err := ValidateTestConfig(config); err != nil {
		fmt.Printf("Validation error: %v\n", err)
		os.Exit(1)
	}

	executeConfig(config, outputPath, format)
}

func executeConfig(config *TestConfig, outputPath, format string) {
	fmt.Printf("Starting load test: %d requests | %d phases | %ds duration\n",
		len(config.Requests), len(config.Phases), totalDurationSeconds(config.Phases))

	runner := NewRunner(*config)
	runner.OnProgress(func(e ProgressEvent) {
		pct := 0
		if e.TotalSeconds > 0 {
			pct = (e.CurrentSecond + 1) * 100 / e.TotalSeconds
		}
		fmt.Printf("\r[%-50s] %3d%%  Second %d/%d  Phase %d/%d",
			progressBar(pct), pct,
			e.CurrentSecond+1, e.TotalSeconds,
			e.PhaseIndex+1, e.TotalPhases)
	})
	runner.OnWaiting(func(e WaitingEvent) {
		if e.Pending > 0 {
			fmt.Printf("\r Waiting for %d/%d pending requests...          ", e.Pending, e.Total)
		}
	})
	runner.Run()
	fmt.Println()

	fmt.Println("Test complete. Generating report...")

	reportData := BuildReportData(*config, runner.Collector())

	var output []byte
	if format == "json" {
		var jsonErr error
		output, jsonErr = ExportReportJSON(reportData)
		if jsonErr != nil {
			fmt.Printf("Error generating JSON report: %v\n", jsonErr)
			os.Exit(1)
		}
	} else {
		html, htmlErr := RenderReportHTML(reportData)
		if htmlErr != nil {
			fmt.Printf("Error generating HTML report: %v\n", htmlErr)
			os.Exit(1)
		}
		output = []byte(html)
	}

	if err := os.WriteFile(outputPath, output, 0644); err != nil {
		fmt.Printf("Error writing report: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Report saved to %s\n", outputPath)

	failures := evaluateThresholds(config.Thresholds, reportData)
	if len(failures) > 0 {
		fmt.Println("\nThreshold violations:")
		for _, f := range failures {
			fmt.Printf("  FAIL: %s\n", f)
		}
		os.Exit(1)
	}
}

func progressBar(pct int) string {
	filled := pct / 2
	if filled > 50 {
		filled = 50
	}
	bar := make([]byte, 50)
	for i := range bar {
		if i < filled {
			bar[i] = '='
		} else {
			bar[i] = ' '
		}
	}
	return string(bar)
}

func totalDurationSeconds(phases []Phase) int {
	maxSecond := 0
	for _, p := range phases {
		if p.ToSecond > maxSecond {
			maxSecond = p.ToSecond
		}
	}
	return maxSecond
}
