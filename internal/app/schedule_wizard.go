package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/projects"
)

func (a *App) guidedSchedule(args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("usage: sheep schedule guided <pi|hermes|codex|claude>")
	}
	harness, err := activity.NormalizeHarness(args[0])
	if err != nil {
		return "", err
	}
	switch harness {
	case activity.Pi, activity.Hermes, activity.Codex, activity.Claude:
	default:
		return "", fmt.Errorf("%s does not support Sheep scheduled jobs", harness)
	}
	if !activity.IsInstalled(harness) {
		return "", fmt.Errorf("%s is not installed; install it before creating a scheduled job", harness)
	}

	timeText, err := readInteractiveValue("time of day (HH:MM): ")
	if err != nil {
		return "", err
	}
	if _, err := time.Parse("15:04", timeText); err != nil {
		return "", errors.New("time must use 24-hour HH:MM format")
	}

	fmt.Fprintln(os.Stdout, "frequency:")
	fmt.Fprintln(os.Stdout, "  1. Every day")
	fmt.Fprintln(os.Stdout, "  2. Weekdays")
	fmt.Fprintln(os.Stdout, "  3. Every week")
	frequencyChoice, err := readInteractiveValue("choose 1, 2, or 3: ")
	if err != nil {
		return "", err
	}
	frequency, err := guidedFrequency(frequencyChoice)
	if err != nil {
		return "", err
	}
	weekday := ""
	if frequency == "weekly" {
		weekday, err = readInteractiveValue("weekday (mon, tue, wed, thu, fri, sat, sun): ")
		if err != nil {
			return "", err
		}
		weekday = strings.ToLower(strings.TrimSpace(weekday))
		if !validScheduleWeekday(weekday) {
			return "", errors.New("weekday must be mon, tue, wed, thu, fri, sat, or sun")
		}
	}

	availableProjects, err := a.projects.CheckoutProjects()
	if err != nil {
		return "", err
	}
	if len(availableProjects) == 0 {
		return "", errors.New("create or track a Sheep project before scheduling a recurring job")
	}
	fmt.Fprintln(os.Stdout, "projects:")
	for _, project := range availableProjects {
		fmt.Fprintf(os.Stdout, "  %s - %s\n", project.DisplayName(), project.Path)
	}
	projectText, err := readInteractiveValue("project name: ")
	if err != nil {
		return "", err
	}
	project, err := selectScheduleProject(availableProjects, projectText)
	if err != nil {
		return "", err
	}

	prompt, err := readInteractiveValue("prompt to run on schedule: ")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("prompt cannot be empty")
	}
	jobName := guidedJobName(string(harness), prompt, time.Now())
	createArgs, err := guidedScheduleArgs(string(harness), jobName, project.Name, timeText, frequency, weekday, prompt)
	if err != nil {
		return "", err
	}
	return a.schedule.Execute(createArgs)
}

func guidedFrequency(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "daily", "day":
		return "daily", nil
	case "2", "weekdays", "weekday":
		return "weekdays", nil
	case "3", "weekly", "week":
		return "weekly", nil
	default:
		return "", errors.New("choose 1 for every day, 2 for weekdays, or 3 for every week")
	}
}

func validScheduleWeekday(value string) bool {
	switch value {
	case "mon", "tue", "wed", "thu", "fri", "sat", "sun":
		return true
	default:
		return false
	}
}

func selectScheduleProject(available []projects.Project, value string) (projects.Project, error) {
	needle := strings.TrimSpace(value)
	for _, project := range available {
		if strings.EqualFold(project.Name, needle) || strings.EqualFold(project.DisplayName(), needle) {
			return project, nil
		}
	}
	return projects.Project{}, fmt.Errorf("project %q is not in the available project list", needle)
}

func guidedJobName(harness, prompt string, now time.Time) string {
	words := strings.FieldsFunc(strings.ToLower(prompt), func(value rune) bool {
		return (value < 'a' || value > 'z') && (value < '0' || value > '9')
	})
	slug := strings.Join(words, "-")
	if len(slug) > 32 {
		slug = strings.Trim(slug[:32], "-")
	}
	if slug == "" {
		slug = "review"
	}
	return projects.SanitizeName(fmt.Sprintf("%s-%s-%s", harness, slug, now.Format("20060102-1504")))
}

func guidedScheduleArgs(harness, job, project, timeText, frequency, weekday, prompt string) ([]string, error) {
	if _, err := time.Parse("15:04", timeText); err != nil {
		return nil, errors.New("time must use 24-hour HH:MM format")
	}
	flagName := "--" + frequency
	value := timeText
	switch frequency {
	case "daily", "weekdays":
	case "weekly":
		if !validScheduleWeekday(strings.ToLower(strings.TrimSpace(weekday))) {
			return nil, errors.New("weekday must be mon, tue, wed, thu, fri, sat, or sun")
		}
		value = strings.ToLower(strings.TrimSpace(weekday)) + "@" + timeText
	default:
		return nil, errors.New("frequency must be daily, weekdays, or weekly")
	}
	if strings.TrimSpace(harness) == "" || strings.TrimSpace(job) == "" || strings.TrimSpace(project) == "" || strings.TrimSpace(prompt) == "" {
		return nil, errors.New("harness, job, project, and prompt are required")
	}
	return []string{"create", job, "--provider", harness, "--project", project, flagName, value, "--prompt", prompt}, nil
}
