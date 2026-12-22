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

type alertNotification struct {
	card microsoftteams.AdaptiveCard
}

func (n alertNotification) Messages(_ context.Context, _ any) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.card}}, nil
}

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
	if err := notification.Send(ctx, alertNotification{card: card}, any(recipient)); err != nil {
		panic(err)
	}
	fmt.Println(fake.Count())
	// Output: 1
}
