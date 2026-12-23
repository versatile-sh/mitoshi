package report

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

type notifier interface {
	Send(ctx context.Context, v model.RunView)
}

type telling struct {
	on, asked bool
	sinks     []notify.Spec
	by        notifier
}

func (t *telling) flag(fs *flag.FlagSet, getenv config.Env) {
	t.on = getenv("GITHUB_ACTIONS") == "true"
	fs.BoolFunc("notify", "send this run to the destinations of the configuration (sinks). A job of GitHub Actions does it without being asked, and --notify=false stops it there", func(text string) error {
		on, err := strconv.ParseBool(text)
		if err != nil {
			return errors.New("say true or false")
		}
		t.on, t.asked = on, true
		return nil
	})
}

func (t *telling) start(ctx context.Context, cfg *config.Config, opt notify.Options, say func(string)) (stop func(), err error) {
	t.sinks = cfg.SinkSpecs()
	if !t.on {
		return func() {}, nil
	}
	here, missing := cfg.SinksHere(opt.Getenv)
	if t.asked && len(missing) > 0 {
		return nil, errors.Join(missing...)
	}
	for _, err := range missing {
		say(err.Error() + ", so it is not told of this run.")
	}
	n, err := notify.New(ctx, here, opt)
	if err != nil {
		return nil, err
	}
	t.by = n
	return n.Close, nil
}

func (t telling) tooEarly(v model.RunView) bool {
	if !t.on || v.Run.Status == model.StatusCompleted {
		return false
	}
	v.Run.Conclusion, v.Analysis.Findings = model.ConclusionFailure, nil
	return notify.Raises(t.sinks, v) > 0
}

func (o options) tell(ctx context.Context, v model.RunView) {
	if o.notify.by != nil {
		o.notify.by.Send(ctx, v)
	}
	if o.notify.tooEarly(v) {
		o.say("the run has not ended, so the destinations were not told how it ended. Analyze it again when it has, for example in a workflow that starts with workflow_run.")
		return
	}
	if !o.screen.Terminal || o.format == formatJSON {
		return
	}
	switch told := notify.Raises(o.notify.sinks, v); {
	case o.notify.on && o.notify.asked && told == 0:
		o.say("no destination is set up for this run, so nobody was told.")
	case o.notify.on || o.notify.asked || told == 0:
	case told == 1:
		o.say("1 destination is set up for this run and was not told. Add --notify to tell it.")
	default:
		o.say(fmt.Sprintf("%d destinations are set up for this run and were not told. Add --notify to tell them.", told))
	}
}
