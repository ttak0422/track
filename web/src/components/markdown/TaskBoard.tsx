import { useContext } from "react";
import { TaskBoardContext } from "./context";
import { taskStates } from "../../taskStates";
import type { TaskItem } from "../../types";
export function TaskBoard() {
  const tasks = useContext(TaskBoardContext);

  if (!tasks || tasks.items.length === 0) {
    return <p className="muted">No tasks in this note.</p>;
  }

  return (
    <div className="task-board" role="group" aria-label="Task board">
      <div className="task-board-columns">
        {taskStates.map((state) => {
          const items = tasks.items.filter((item) => item.state === state.name);
          return (
            <section key={state.name} className="task-column" aria-label={`${state.name} column`}>
              <header className="task-column-header">
                <span className="task-column-name">{state.name}</span>
                <span className="task-column-count">{items.length}</span>
              </header>
              {items.map((item) => (
                <TaskCard key={item.line} item={item} />
              ))}
            </section>
          );
        })}
      </div>
    </div>
  );
}

function TaskCard({ item }: { item: TaskItem }) {
  return (
    <article className={`task-card${item.done ? " task-card-done" : ""}`}>
      <div className="task-card-text">{item.text === "" ? "(untitled task)" : item.text}</div>
      <div className="task-card-meta">
        {item.priority ? <span className="task-chip task-chip-priority">#{item.priority}</span> : null}
        {item.scheduled ? <span className="task-chip">▷ {item.scheduled}</span> : null}
        {item.due ? <span className="task-chip task-chip-due">! {item.due}</span> : null}
        {item.completed ? <span className="task-chip">✓ {item.completed}</span> : null}
      </div>
    </article>
  );
}
