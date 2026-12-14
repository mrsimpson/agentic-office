package speaker

import "math"

// SameVoice is the similarity from which a stretch counts as a voice that was heard before. It is
// below Threshold, because the stretches of other voices are often short and their embeddings
// vary more than the voice print, which is made from 20 s of speech. Voices of different people
// scored below 0.4 in the measurements of the spike.
const SameVoice = 0.45

// Voices tells the other voices of a local recording apart (dec-local-recording): each stretch
// joins the most similar voice that was heard before, or starts a new one. It keeps the mean
// embedding of each voice, in memory only.
type Voices struct {
	means [][]float32
	count []int
}

// Assign returns the number of the voice of an embedding, from 1, in the order in which the
// voices were first heard.
func (v *Voices) Assign(e []float32) int {
	best, bestScore := -1, float32(SameVoice)
	for i, m := range v.means {
		if s := Similarity(e, m); s >= bestScore {
			best, bestScore = i, s
		}
	}
	if best < 0 {
		v.means = append(v.means, append([]float32(nil), e...))
		v.count = append(v.count, 1)
		return len(v.means)
	}
	// The running mean of the voice, normalised to length 1 again.
	m, n := v.means[best], float32(v.count[best])
	var norm float64
	for i := range m {
		m[i] = (m[i]*n + e[i]) / (n + 1)
		norm += float64(m[i]) * float64(m[i])
	}
	if norm = math.Sqrt(norm); norm > 0 {
		for i := range m {
			m[i] = float32(float64(m[i]) / norm)
		}
	}
	v.count[best]++
	return best + 1
}
