package microsoftteams_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
)

func Example() {
	card := microsoftteams.NewAdaptiveCard().
		Title("Build complete").
		Content(microsoftteams.NewTextBlock().SetText("All checks passed")).
		Actions(microsoftteams.NewActionOpenUrl().
			SetTitle("View build").
			SetURL("https://example.com/builds/42"))

	fmt.Println(card.ToPayload()["type"])
	// Output: message
}
