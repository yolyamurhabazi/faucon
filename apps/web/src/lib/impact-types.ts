export interface ImpactPageMeta { current_page:number; last_page:number; per_page:number; total:number }
export interface ImpactSkillOption { public_id:string; slug:string; title:string }
export interface ImpactGoalSummary { public_id:string; goal_type:string; title:string; target_role?:string; strategy:string; status:string; progress:number; path_count:number; outcome_count:number; created_at:string }
export interface ImpactGoalSkill extends ImpactSkillOption { importance:string; current_level:number; target_level:number; gap:number; progress_percent:number; evidence_count:number }
export interface ImpactStep { public_id:string; position:number; step_type:string; title:string; description?:string; status:"pending"|"in_progress"|"completed"|"skipped"; is_required:boolean; estimated_hours:number; estimated_cost_minor:number; due_at?:string; evidence_public_id?:string; metadata:Record<string,unknown>; completed_at?:string }
export interface ImpactPath { public_id:string; strategy:string; version:number; status:string; summary?:string; estimated_hours:number; estimated_cost_minor:number; currency:string; explanation:Record<string,unknown>; generated_at:string; steps:ImpactStep[] }
export interface ImpactOutcome { public_id:string; outcome_type:string; title:string; description?:string; verification_status:string; occurred_at:string; verified_at?:string; metadata:Record<string,unknown>; created_at:string }
export interface ImpactEvidenceOption { public_id:string; skill_id:string; skill_title:string; evidence_type:string; verified:boolean }
export interface ImpactProgress { score:number; components:Record<"skills"|"steps"|"evidence",number>; weights:Record<"skills"|"steps"|"evidence",number>; explanation:string }
export interface ImpactGoal extends ImpactGoalSummary { description?:string; target_country?:string; work_arrangement:string; preferred_language:string; weekly_hours:number; budget_minor?:number|null; currency:string; target_date?:string; constraints:Record<string,unknown>; insights_enabled:boolean; skills:ImpactGoalSkill[]; active_path?:ImpactPath; outcomes:ImpactOutcome[]; evidence_options:ImpactEvidenceOption[]; progress_detail:ImpactProgress }
export interface ImpactWorkspaceData { goals:ImpactGoalSummary[]; skill_catalog:ImpactSkillOption[]; pagination:ImpactPageMeta }
export interface ImpactEnvelope<T> { success:boolean; data?:T; error?:{code?:string;message?:string}; meta?:Record<string,unknown> }
export interface ImpactMutation { goal:ImpactGoal; reused:boolean }
