export interface Model {
  id: string;
  name: string;
}

export interface ModelList {
  models: Model[];
  /** The id of the model the next translation uses. */
  selected: string;
}

export interface ModelsApi {
  list(provider: string): Promise<ModelList>;
  choose(provider: string, model: string): Promise<void>;
}
