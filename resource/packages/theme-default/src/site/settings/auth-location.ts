export interface AuthLocationFields {
  continent?: string;
  country?: string;
  province?: string;
  city?: string;
  isp?: string;
}

export function authLocationText(value: object) {
  const fields = value as AuthLocationFields;
  return [fields.continent, fields.country, fields.province, fields.city, fields.isp]
    .map((part) => part?.trim())
    .filter((part): part is string => Boolean(part))
    .join(" / ");
}
