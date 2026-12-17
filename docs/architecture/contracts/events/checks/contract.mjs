import { readFileSync } from 'node:fs';
import Ajv2020 from 'ajv/dist/2020.js';
import addFormats from 'ajv-formats';

const load = (name) => JSON.parse(readFileSync(new URL('../' + name, import.meta.url), 'utf8'));
export const registry = load('registry.json');
export const examples = load('examples.json');

const ajv = new Ajv2020({ strict: true, strictRequired: false, validateFormats: true });
addFormats(ajv, { mode: 'full', formats: ['uuid', 'date-time'] });

const envelopeSchema = load('envelope.schema.json');
const validateEnvelope = ajv.compile(envelopeSchema);
const eventSchemas = new Map(Object.entries(registry.events).map(([type, route]) => {
  const schema = load(route.schema);
  const fields = new Set(Object.keys(schema.properties));
  const numericIdentities = Object.entries(schema.properties)
    .filter(([, field]) => field.type === 'integer' || field.oneOf?.some((option) => option.type === 'integer'))
    .map(([name]) => name);
  const revisions = Object.keys(schema.properties).filter((name) => name.endsWith('_revision'));
  return [type, { validate: ajv.compile(schema), fields, numericIdentities, revisions }];
}));
const envelopeFields = new Set(Object.keys(envelopeSchema.properties));

export function wireValueBytes(event) {
  return Buffer.byteLength(JSON.stringify(event), 'utf8');
}

// Retain original numeric tokens by holder/property, including tokens that round to safe integers.
// Only the selected supported schema decides which tokens are numeric identities.
const numericTokens = new WeakMap();
// Raw Kafka input is authoritative; Number values alone cannot establish lexical identity validity.
export function decodeRaw(rawValue) {
  const bytes = Buffer.isBuffer(rawValue) ? rawValue : Buffer.from(rawValue, 'utf8');
  if (bytes.length > registry.maxValueBytes) throw new Error('value-too-large');
  const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  return JSON.parse(text, function (key, value, context) {
    if (typeof value === 'number') {
      if (!numericTokens.has(this)) numericTokens.set(this, new Map());
      numericTokens.get(this).set(key, context.source);
    }
    if (typeof value === 'number' && Number.isInteger(value) && !Number.isSafeInteger(value)) {
      if (!/^-?[0-9]+$/.test(context.source)) return value;
      return BigInt(context.source);
    }
    return value;
  });
}

// Ajv checks shape using an integer surrogate; exact identity tokens/ranges are checked separately.
function schemaValue(value) {
  if (typeof value === 'bigint') return Number.MAX_SAFE_INTEGER;
  if (Array.isArray(value)) return value.map(schemaValue);
  if (value && typeof value === 'object') return Object.fromEntries(
    Object.entries(value).map(([key, item]) => [key, schemaValue(item)]));
  return value;
}

function validNumericIdentities(data, fields) {
  if (!data || typeof data !== 'object') return true; // Payload schema classifies wrong shapes.
  for (const name of fields) {
    const value = data[name];
    if (typeof value !== 'number' && typeof value !== 'bigint') continue;
    const token = numericTokens.get(data)?.get(name);
    if (token !== undefined) {
      // Canonical positive decimal integer token: no sign, fraction, exponent or leading zero.
      if (!/^[1-9][0-9]*$/.test(token) || token.length > 19 || BigInt(token) > 9223372036854775807n) return false;
    } else if (typeof value === 'bigint' || (Number.isInteger(value) && !Number.isSafeInteger(value))) {
      return false; // Object-only fixtures must not claim an already rounded identity is authoritative.
    }
  }
  return true;
}

export function checkConsumer(record) {
  let event;
  try {
    event = record.rawValue === undefined ? record.event : decodeRaw(record.rawValue);
    if (record.rawValue === undefined && wireValueBytes(event) > registry.maxValueBytes) return 'value-too-large';
  } catch (error) {
    return ['value-too-large', 'invalid-numeric-identity'].includes(error.message) ? error.message : 'invalid-envelope';
  }
  if (!event || typeof event !== 'object' || Array.isArray(event)) return 'invalid-envelope';
  if (!validateEnvelope(event)) return 'invalid-envelope';
  const schema = eventSchemas.get(event.type);
  if (!schema) return 'skip-unsupported-type';
  if (!validNumericIdentities(event.data, schema.numericIdentities)) return 'invalid-numeric-identity';
  let projected;
  try { projected = schemaValue(event.data); } catch { return 'invalid-payload'; }
  if (!schema.validate(projected)) return 'invalid-payload';
  const route = registry.events[event.type];
  const producer = registry.producers[route.producer];
  if (event.source !== producer.source || record.topic !== producer.topic ||
      event.subject !== String(event.data[route.subjectField]) || record.key !== event.subject) return 'routing-mismatch';
  for (const key of schema.revisions) {
    // Selected schema has already asserted the declared string's integer lexical form.
    if (event.data[key] !== undefined && BigInt(event.data[key]) > 9223372036854775807n) return 'invalid-payload';
  }
  if (event.type === 'astracode.contest.starting-soon.v1') {
    const d = event.data;
    if (Date.parse(d.starts_at) - Date.parse(d.remind_at) !== 1800000 || d.expires_at !== d.starts_at ||
        Date.parse(event.time) < Date.parse(d.remind_at) || Date.parse(event.time) >= Date.parse(d.expires_at)) return 'invalid-payload';
  }
  return 'accepted';
}

export function checkProducer(record) {
  const result = checkConsumer(record);
  if (result === 'skip-unsupported-type') return 'unsupported-producer-type';
  if (result !== 'accepted') return result;

  const { topic, key, context } = record;
  const event = record.rawValue === undefined ? record.event : decodeRaw(record.rawValue);
  const route = registry.events[event.type];
  const producer = registry.producers[route.producer];
  const aggregate = event.data[route.subjectField];
  if (event.source !== producer.source || topic !== producer.topic ||
      event.subject !== String(aggregate) || key !== event[registry.kafkaKey]) {
    return 'routing-mismatch';
  }
  if (Object.keys(event).some((field) => !envelopeFields.has(field))) return 'undeclared-envelope-field';
  const { fields } = eventSchemas.get(event.type);
  if (Object.keys(event.data).some((field) => !fields.has(field))) return 'undeclared-payload-field';

  const origin = context?.origin;
  if (!['request', 'scheduled', 'unknown'].includes(origin) ||
      (route.correlation === 'scheduled-only' && origin !== 'scheduled')) {
    return 'invalid-correlation';
  }
  if (!Object.hasOwn(context, 'originatingRequestId')) {
    return Object.hasOwn(event, 'correlationid') ? 'invalid-correlation' : 'accepted';
  }
  // Envelope validation has already checked the UUID format of a present correlationid.
  return origin === 'request' && Object.hasOwn(event, 'correlationid') &&
    event.correlationid === context.originatingRequestId ? 'accepted' : 'invalid-correlation';
}
