package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	evaluation "go-judge-system/services/ai/internal/eval"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 && args[0] == "history" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: eval history REPORT.json [REPORT.json ...] > history.html")
			return 2
		}
		if err := evaluation.History(os.Stdout, args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		return 0
	}
	var opts evaluation.Options
	flags := flag.NewFlagSet("eval", flag.ContinueOnError)
	flags.BoolVar(&opts.Live, "live", false, "enable paid OpenRouter requests")
	flags.StringVar(&opts.Suite, "suite", "all", "live suite: all, rag, locked, intent or support")
	flags.StringVar(&opts.Dataset, "dataset", "public-v1", "dataset: public-v1 or public-v2")
	flags.StringVar(&opts.Split, "split", "all", "public-v2 cases: all, dev or test")
	flags.IntVar(&opts.Limit, "limit", 0, "maximum live cases, 0 for the complete selected suite")
	flags.Float64Var(&opts.BudgetUSD, "budget-usd", 0, "required live spend budget in USD (up to 0.25)")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments")
		return 2
	}
	if opts.Live {
		opts.APIKey = os.Getenv("AI_API_KEY")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	report, err := evaluation.Run(ctx, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if !report.Passed {
		return 1
	}
	return 0
}
