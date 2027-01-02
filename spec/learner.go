package spec

import "context"

// Learner works out how a site searches when nothing else tells.
type Learner interface {
	Learn(ctx context.Context, host string) (Recipe, error)
	Search(ctx context.Context, host string, r Recipe, word string) (ActionResult, error)
}

// LearnerFor is a Learner that works with the settings of an engine. The engine calls For with its own, and one that already
// has some gives itself.
type LearnerFor interface {
	Learner
	For(Settings) Learner
}

// LearnerForPlatforms is a Learner that knows at sight the sites of some platforms: see Platform.Learn. The engine calls
// ForPlatforms with its own, and one that already has some gives itself.
type LearnerForPlatforms interface {
	Learner
	ForPlatforms([]Platform) Learner
}
