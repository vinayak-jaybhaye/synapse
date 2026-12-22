// The same community or account gets the same fallback color on every surface.
const communityTones = [
  "community-tone-violet",
  "community-tone-blue",
  "community-tone-teal",
  "community-tone-berry",
  "community-tone-amber",
  "community-tone-green",
] as const;

export function communityTone(id: string): string {
  let hash = 0;
  for (let index = 0; index < id.length; index++) {
    hash = (Math.imul(hash, 31) + id.charCodeAt(index)) >>> 0;
  }
  return communityTones[hash % communityTones.length];
}
