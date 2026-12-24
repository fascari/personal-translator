package translate

type (
	Profile struct {
		Instructions string
	}
)

func Neutral() Profile {
	return Profile{
		Instructions: "Write natural, everyday American English with contractions and simple words. Do not make the text more formal or more polished than the source.",
	}
}
