export const KIND_COLORS: Record<string, string> = {
  folder: "#5b8def",
  video: "#ef5d6c",
  image: "#f5a524",
  audio: "#a970ff",
  archive: "#c48a5a",
  code: "#2fbf9b",
  document: "#d9c84f",
  app: "#8392ab",
  data: "#45bcd6",
  other: "#5f6878",
  hidden: "#394050",
};

export const KIND_LABELS: Record<string, string> = {
  folder: "Folders",
  video: "Video",
  image: "Images",
  audio: "Audio",
  archive: "Archives & disk images",
  code: "Code",
  document: "Documents",
  app: "Apps & libraries",
  data: "Databases & logs",
  other: "Other",
};

export const color = (kind: string) => KIND_COLORS[kind] ?? KIND_COLORS.other;
