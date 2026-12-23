package studio

var HoldNoteTextForTest = holdNoteText
var LaneSubsForTest = laneSubs
var AwayNextDigestForTest = awayNextDigest

func BuildBillingForTest(l Loop) *BillingView { return buildBilling(l, &noteSet{}) }
