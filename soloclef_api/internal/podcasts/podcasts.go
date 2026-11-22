// Package podcasts serves the podcast routes: the voices and languages a
// brief may choose from, an audible sample of a voice, creating a podcast,
// editing and approving its brief, the lifecycle transitions, the detail and
// the delete: eleven routes. The audio itself is the artifact's and is
// served elsewhere.
//
// A podcast is a row in `podcast_runs` that moves through a small state
// machine: a brief is proposed and reviewed (`awaiting_brief`), approved
// (`drafting`), voiced (`rendering`) and delivered (`ready`). A finished
// episode can be sent back to the brief gate for a new take, and that can be
// undone while the old audio is still there. The apps read the status again
// when the change stream says an output moved; these routes are the
// actions, and the reads of the brief and the transcript.
//
// Which voices exist is soloclef_assistant/voices' business. This package asks it for
// the roster and never looks past it.
//
// # Rules
//
//   - A transition is written only from the status it was decided on
//     (queries.sql, MovePodcast), so of two approvals that race the second
//     is a 409 and only one draft is queued.
//   - An approval whose draft cannot be queued is undone and answered 503,
//     never left `drafting` with nothing queued to draft it.
//   - A brief that is stored but cannot be read -- `{}`, or one a later
//     version of the app no longer accepts -- is refused by the approval and
//     the regeneration with a 422, before anything is written.
//   - The detail of such a podcast is still answered, with `"spec": null`,
//     instead of a 500. The same goes for a transcript that cannot be read.
//   - The three transitions answer the episode's `artifact_id`.
//   - A podcast is its owner's alone: every statement names the caller as
//     the owner, and another account's podcast is "Podcast not found", the
//     same answer as one that does not exist, so an id cannot be probed for.
//   - An id no row can have -- past the column's range -- is a 404, not a 500.
//   - A 500 keeps its CORS headers, so a browser can read the envelope.
//   - The voices and the languages need a signed-in caller.
//   - A voice sample cannot be turned into a speech service: the caller
//     picks a voice and nothing else, and each voice is synthesised once for
//     the deployment (voice_routes.go, soloclef_assistant/voices/samples.go),
//     shared by every API container.
//   - An edited brief's voices are checked against the roster: each must
//     exist and speak the brief's language (brief_route.go), so an unknown
//     voice fails at the form, not in the render after the transcript was
//     paid for.
//   - An edit is written only if the brief is still at the version and the
//     status it was checked against, so of two edits that race one is a 409.
//   - An edit that does not mention a speaker's delivery note keeps it. The
//     web app's form does not know the field, so a save must not erase the
//     notes voice casting wrote.
//   - A new podcast's thread must be one of the caller's own.
//   - A new podcast whose minimum length exceeds its maximum is a 422.
//   - A last brief that cannot be read costs a new podcast its defaults, not
//     its creation.
//   - A body's numbers must be numbers and its keys must be known: `"2"`,
//     `true` and a misspelt `speaker_count` are refused instead of being
//     coerced or ignored.
//   - Cancelling a podcast that is already cancelled is answered as done.
//   - Nothing here touches billing (action_route.go).
package podcasts

// The paths, under /api/v1.
const (
	VoicesPath     = "/api/v1/podcasts/voices"
	LanguagesPath  = "/api/v1/podcasts/languages"
	PreviewPath    = "/api/v1/podcasts/voices/{voice_id}/preview"
	CreatePath     = "/api/v1/podcasts"
	DetailPath     = "/api/v1/podcasts/{podcast_id}"
	BriefPath      = "/api/v1/podcasts/{podcast_id}/spec"
	ApprovePath    = "/api/v1/podcasts/{podcast_id}/brief/approve"
	RegeneratePath = "/api/v1/podcasts/{podcast_id}/transcript/regenerate"
	RevertPath     = "/api/v1/podcasts/{podcast_id}/regenerate/revert"
	CancelPath     = "/api/v1/podcasts/{podcast_id}/cancel"
	DeletePath     = "/api/v1/podcasts/{podcast_id}"
)

// DraftTask is the podcast job's name (soloclef_worker/internal/podcast),
// which drafts the transcript and then voices it, in one job.
// soloclef_celery/routing sends it to the heavy queue.
const DraftTask = "podcast.draft_transcript"

// What a caller is told. The web app shows these sentences as they are, so
// they change only with it.
const (
	podcastAbsent    = "Podcast not found"
	deleted          = "Podcast deleted successfully"
	noBriefToDraft   = "cannot draft without a brief"
	noBriefToRedo    = "cannot regenerate without a brief"
	noEpisode        = "no finished episode to fall back to"
	nothingToRedo    = "nothing to regenerate from "
	episodeExists    = "a finished episode exists; revert the regeneration instead"
	notAtTheGate     = "the brief can only be edited while awaiting_brief, not "
	briefUnreadable  = "the stored brief cannot be read; regenerate the podcast or edit its brief"
	changedMeanwhile = "the podcast changed while this was being done; refresh and try again"
	queueFailed      = "Failed to queue the transcript draft. Please try again."

	// The voice catalogue's three ways of not answering, and the sample's.
	noSpeechService     = "No TTS provider configured"
	voicesUnavailable   = "The voices could not be loaded just now. Please try again."
	voicesMisconfigured = "Podcast voices are not set up correctly on this server."
	sampleUnavailable   = "The voice sample could not be played just now. Please try again."
	voiceAbsent         = "Unknown voice"
	threadAbsent        = "Thread not found"
)
