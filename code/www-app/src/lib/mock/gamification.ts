export type Difficulty = "decouverte" | "niveau1" | "approfondissement";

export const DifficultyLabels: Record<Difficulty, string> = {
  decouverte: "Découverte",
  niveau1: "Intermédiaire",
  approfondissement: "Approfondissement",
};

export const DifficultyDescriptions: Record<Difficulty, string> = {
  decouverte: "Idéal pour débuter en douceur, sans prérequis.",
  niveau1: "Le rythme standard, pour progresser pas à pas.",
  approfondissement: "Projets ambitieux et techniques avancées.",
};
