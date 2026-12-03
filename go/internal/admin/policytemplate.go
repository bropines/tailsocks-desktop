package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func language(russian bool) string {
	if russian {
		return "ru"
	}
	return "en"
}

// PolicyTemplates needs no secret, and asks nobody: it only lists what was
// downloaded before.
func (c *Console) PolicyTemplates(p protocol.AdminPolicyTemplatesParams) (protocol.AdminPolicyTemplates, error) {
	out := protocol.AdminPolicyTemplates{Templates: []protocol.AdminPolicyTemplate{}}
	all, err := c.Profiles()
	if err != nil {
		return out, err
	}
	n := slices.IndexFunc(all.Profiles, func(q protocol.AdminProfile) bool { return q.ID == p.Profile })
	if n < 0 {
		return out, noProfile(p.Profile)
	}
	headscale := all.Profiles[n].Kind == kindHeadscale
	templates, err := c.templateList()
	if err != nil {
		return out, err
	}
	for _, t := range templates {
		if headscale && t.Headscale.Supported == policy.HeadscaleNone {
			out.Unusable++
			continue
		}
		out.Templates = append(out.Templates, templateView(t, headscale, language(p.Russian)))
	}
	out.Remote = c.remoteView(downloaded(templates))
	return out, nil
}

func downloaded(all []*policy.Template) (n int) {
	for _, t := range all {
		if t.Downloaded {
			n++
		}
	}
	return n
}

func templateView(t *policy.Template, headscale bool, language string) protocol.AdminPolicyTemplate {
	out := protocol.AdminPolicyTemplate{
		ID: t.ID, Category: t.Category, Title: t.Title.In(language), Description: t.Description.In(language),
		Downloaded: t.Downloaded, Version: t.Version,
	}
	if headscale {
		out.Partial, out.Note = t.Headscale.Supported != policy.HeadscaleFull, t.Headscale.Note.In(language)
	}
	defaults := t.Defaults()
	for i := range t.Params {
		p := &t.Params[i]
		param := protocol.AdminPolicyTemplateParam{
			ID: p.ID, Kind: string(p.Kind), Label: p.Label.In(language), Help: p.Help.In(language),
			Required: p.Required, Multi: p.Multi, Items: defaults[p.ID].Items, On: defaults[p.ID].On,
			Autogroups: p.Autogroups(headscale),
		}
		for _, kind := range p.Kinds(headscale) {
			param.Takes = append(param.Takes, string(kind))
		}
		for _, o := range p.Options {
			param.Options = append(param.Options, protocol.AdminPolicyTemplateOption{Value: o.Value, Label: o.Label.In(language)})
		}
		out.Params = append(out.Params, param)
	}
	return out
}

// PolicyPlan only makes a text. The way to save it is a review.
func (c *Console) PolicyPlan(ctx context.Context, p protocol.AdminPolicyPlanParams) (out protocol.AdminPolicyPlan, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	templates, err := c.templateList()
	if err != nil {
		return out, err
	}
	n := slices.IndexFunc(templates, func(t *policy.Template) bool { return t.ID == p.Template })
	if n < 0 {
		return out, bad(errors.New("there is no such template"))
	}
	t := templates[n]
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	tailnet, devices, missing := s.policyLists(ctx)
	out.Missing = missing
	values := map[string]policy.ParamValue{}
	for _, v := range p.Values {
		values[v.Param] = policy.ParamValue{Items: v.Items, On: v.On}
	}
	plan := t.Plan(p.Text, values, tailnet, language(p.Russian))
	for _, issue := range plan.Issues {
		out.Problems = append(out.Problems, protocol.AdminPolicyProblem{
			Code: string(issue.Kind), Param: issue.Param, Value: clean(issue.Value), Existing: clean(issue.Existing),
		})
	}
	out.Kept = plan.Kept
	f, issue := parsePolicy(p.Text)
	if issue != nil {
		return out, nil // a problem says so
	}
	checkValues(&out, t, values, f.Model(), tailnet.Headscale)
	for _, check := range plan.Checks {
		if check.Holds {
			out.Noted = append(out.Noted, notedView(check, f, devices, language(p.Russian)))
		}
	}
	if len(out.Problems) > 0 {
		return out, nil
	}
	if err := checkPolicySize(plan.Text); err != nil {
		return out, bad(err)
	}
	out.Text, out.Diff = plan.Text, &protocol.AdminPolicyReview{}
	compared(out.Diff, plan.Diff)
	return out, nil
}

// checkValues looks at the selectors that were chosen or typed.
func checkValues(out *protocol.AdminPolicyPlan, t *policy.Template, values map[string]policy.ParamValue, m *policy.Model, headscale bool) {
	for i := range t.Params {
		param := &t.Params[i]
		for _, word := range values[param.ID].Items {
			problem := param.Check(word, m, headscale)
			view := protocol.AdminPolicyProblem{Code: string(problem), Param: param.ID, Value: clean(word)}
			switch {
			case problem == policy.ProblemNone:
			case problem.Only():
				out.Hints = append(out.Hints, view)
			default:
				out.Problems = append(out.Problems, view)
			}
		}
	}
}

func notedView(check policy.CheckResult, f *policy.File, devices []protocol.AdminDevice, language string) protocol.AdminPolicyNoted {
	out := protocol.AdminPolicyNoted{Text: check.Note.In(language), Broad: cleanAll(check.Broad)}
	for _, path := range check.Paths {
		if line := f.Line(path); line > 0 {
			out.Lines = append(out.Lines, line)
		}
	}
	for _, relay := range check.Relays[:min(len(check.Relays), maxValues)] {
		name := relay.DeviceID
		if n := slices.IndexFunc(devices, func(d protocol.AdminDevice) bool { return d.ID == relay.DeviceID }); n >= 0 {
			name = devices[n].Name
		}
		out.Devices = append(out.Devices, protocol.AdminPolicyNote{Code: string(relay.Problem), Detail: name})
	}
	return out
}
