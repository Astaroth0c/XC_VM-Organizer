export type TaskStatus = 'running' | 'completed' | 'failed' | 'paused';
export type TaskUpdate = { id:string; name:string; origin:string; status:TaskStatus; percent?:number; detail?:string; startedAt:number; updatedAt:number };
let sequence=0;
const emit=(task:TaskUpdate)=>window.dispatchEvent(new CustomEvent<TaskUpdate>('xcvm:task', {detail:task}));
export function startTask(name:string,origin:string,detail='Preparando operação...'){
 const now=Date.now();const task:TaskUpdate={id:'task-'+now+'-'+(++sequence),name,origin,status:'running',detail,startedAt:now,updatedAt:now};emit(task);return task.id;
}
export function updateTask(id:string,patch:Partial<Pick<TaskUpdate,'percent'|'detail'|'status'>>){
 window.dispatchEvent(new CustomEvent('xcvm:task-update',{detail:{id,...patch,updatedAt:Date.now()}}));
}
export function finishTask(id:string,status:Exclude<TaskStatus,'running'>,detail:string){
 updateTask(id,{status,detail,percent:status==='completed'?100:undefined});
}
