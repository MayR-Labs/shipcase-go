const secretRecipe = "sample-business-logic";

export const shout = (s: string) => `${s.toUpperCase()}! ${secretRecipe.length}`;
