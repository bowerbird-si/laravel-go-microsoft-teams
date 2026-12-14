package laravelmicrosoftteams_test

import (
	"context"
	"fmt"

	"github.com/bowerbird-si/laravel-go-microsoft-teams"
	"github.com/bowerbird-si/laravel-go-microsoft-teams/laravelmicrosoftteams"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/notification"
)

func ExampleNamedRoute() {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}),
		Packages: []laravel.Package{laravelmicrosoftteams.New(func(cfg *laravelmicrosoftteams.Config) {
			cfg.SetWebhook("alerts", "https://webhook.example.test/alerts")
		})},
	})
	if err != nil {
		panic(err)
	}
	defer app.Close()

	ctx := app.Context(context.Background())
	fake, err := laravelmicrosoftteams.From(ctx).InstallFake()
	if err != nil {
		panic(err)
	}

	card := microsoftteams.Create().Title("Build finished")
	recipient := notification.Routes{laravelmicrosoftteams.ChannelName: laravelmicrosoftteams.NamedRoute("alerts")}
	if err := notification.Send(ctx, message{card: &card}, any(recipient)); err != nil {
		panic(err)
	}
	fmt.Println(fake.Count())
	// Output: 1
}
