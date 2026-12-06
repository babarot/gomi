package ui

import (
	"log/slog"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/gomi/internal/ui/components/confirm"
)

func Confirm(prompt string) bool {
	m := newConfirmModel(prompt)

	p := tea.NewProgram(&m)
	if _, err := p.Run(); err != nil {
		slog.Error("confirm failed", "error", err)
		return false
	}

	return m.Selected().IsAccepted()
}

func ConfirmYes(prompt string) bool {
	m := newConfirmYesModel(prompt)

	p, err := tea.NewProgram(&m).Run()
	if err != nil {
		slog.Error("confirmYes failed", "error", err)
		return false
	}

	m2, ok := p.(*confirm.YesValidationModel)
	if !ok {
		return false
	}
	return m2.IsAccepted()
}

func newConfirmModel(prompt string) confirm.Model {
	m := confirm.New()
	m.Prompt = prompt
	m.DefaultValue = confirm.Denied
	m.Rendering = confirm.ImmediateInput
	m.AcceptedDecisionText = "Yes"
	m.DeniedDecisionText = "No"
	m.Placeholder = "y/n"
	return m
}

func newConfirmYesModel(prompt string) confirm.YesValidationModel {
	m := confirm.NewYesValidation()
	m.Prompt = prompt
	return m
}
