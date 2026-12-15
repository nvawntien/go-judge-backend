export type ContestState =
  'draft' | 'scheduling' | 'upcoming' | 'running' | 'reconciling' | 'finished';

/** Owner-controlled public contract in PR116; identities never pass through Number. */
export interface Contest {
  tab_switch_rule?: boolean;
  contest_id: string;
  title: string;
  starts_at: string;
  ends_at: string;
  schedule_revision: string;
  state: ContestState;
  problem_ids: string[];
  capabilities: { registration: boolean; submission: boolean; reminders: false };
}

export interface ContestPage {
  items: Contest[];
  total: number;
  page: number;
  page_size: number;
}

export interface ContestRegistration {
  registered: boolean;
  registration_id: string | null;
}

export interface ContestStanding {
  rank: number;
  user_id: string;
  solved: number;
  penalty_minutes: number;
  problems: {
    problem_id: string;
    solved: boolean;
    wrong_attempts: number;
    pending: boolean;
    penalty_minutes: number;
  }[];
}

export interface ContestStandings {
  tab_switch_rule?: boolean;
  contest_id: string;
  schedule_revision: string;
  standings_revision: string;
  finalized: boolean;
  rows: ContestStanding[];
}
