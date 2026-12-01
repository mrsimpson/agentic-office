// The voices of the films: who speaks with which voice of ElevenLabs. The narrator explains the
// film, and each human of the cast gets a voice of their own. Agents have no voice: they write.
// The films share one piece of music.
// The IDs are standard voices that every ElevenLabs account has.
module.exports = {
  model: 'eleven_multilingual_v2',
  narrator: { id: 'JBFqnCBsd6RMkjVDRZzb', name: 'George' },
  ada: { id: 'Xb7hH8MSUJpSbSDYk0k2', name: 'Alice' },
  grace: { id: 'XrExE9yKIg1WjnnlVkGX', name: 'Matilda' },
  // The music under both films: one piece, made with the music generator of ElevenLabs from a
  // description (calm, warm ambient electronic, about 95 BPM, no drums, no vocals). "level" is its
  // volume in the pauses (1 is the file as it is). While someone speaks, "duck" lowers it further:
  // above the threshold, the music is turned down by the ratio.
  music: {
    file: 'music/bed.mp3',
    level: 0.32,
    fadeIn: 1.5,
    fadeOut: 3.5,
    duck: { threshold: 0.02, ratio: 10, attack: 60, release: 900 },
  },
};
