interface GeneratedImageNoteProps {
  caption?: string;
}

export function GeneratedImageNote({caption}: GeneratedImageNoteProps) {
  return (
    <p className="generated-image-note">
      {caption ? `${caption} · visuel non contractuel` : 'Visuel non contractuel'}
    </p>
  );
}
