package testutils

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/stretchr/testify/require"
)

func TestUpgradeVersionSelection(t *testing.T) {
	now := time.Date(2025, time.January, 15, 0, 0, 0, 0, time.UTC)
	supported := []string{"1.29", "1.30", "1.31"}
	info := func(latestRelease *time.Time) []ekstypes.ClusterVersionInformation {
		return []ekstypes.ClusterVersionInformation{
			{ClusterVersion: aws.String("1.31"), ReleaseDate: latestRelease},
			{ClusterVersion: aws.String("1.30"), ReleaseDate: aws.Time(now.AddDate(0, -4, 0))},
			{ClusterVersion: aws.String("1.29"), ReleaseDate: aws.Time(now.AddDate(0, -8, 0))},
		}
	}
	released, unreleased := aws.Time(now.AddDate(0, 0, -1)), aws.Time(now.AddDate(0, 0, 1))

	for _, tt := range []struct {
		name          string
		latestRelease *time.Time
		testVersion   string
		current, next string
		wantErr       bool
	}{
		{name: "upgrades to the next released version", latestRelease: released, testVersion: "1.30", current: "1.30", next: "1.31"},
		{name: "upgrades from the previous version when testing the latest", latestRelease: released, testVersion: "1.31", current: "1.30", next: "1.31"},
		{name: "skips an unreleased version", latestRelease: unreleased, testVersion: "1.30", current: "1.29", next: "1.30"},
		{name: "keeps an unreleased version that is explicitly requested", latestRelease: unreleased, testVersion: "1.31", current: "1.30", next: "1.31"},
		{name: "keeps a version without a release date", testVersion: "1.30", current: "1.30", next: "1.31"},
		{name: "rejects an unsupported version", latestRelease: released, testVersion: "1.20", wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			versions := excludeUnreleasedVersions(supported, info(tt.latestRelease), tt.testVersion, now)
			current, next, err := selectUpgradeVersions(versions, tt.testVersion)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.current, current)
			require.Equal(t, tt.next, next)
		})
	}
}
