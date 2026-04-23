import { createSignal, For } from 'solid-js';
import { createCharacter } from '../network/WebSocketClient';

const AVAILABLE_MODELS = [
  "animals/animal-bunny.glb",
  "animals/animal-cat.glb",
  "animals/animal-dog.glb",
  "animals/animal-elephant.glb",
  "animals/animal-fish.glb",
  "animals/animal-giraffe.glb",
  "animals/animal-lion.glb",
  "animals/animal-monkey.glb",
  "animals/animal-pig.glb",
  "animals/animal-tiger.glb",
];

export default function CreateCharacterScreen() {
  const [selectedModel, setSelectedModel] = createSignal(AVAILABLE_MODELS[0]);

  const handleSubmit = (e: Event) => {
    e.preventDefault();
    createCharacter(selectedModel());
  };

  return (
    <div style={{
      position: 'fixed',
      top: 0,
      left: 0,
      width: '100vw',
      height: '100vh',
      background: 'rgba(15, 23, 42, 0.9)',
      display: 'flex',
      'flex-direction': 'column',
      'align-items': 'center',
      'justify-content': 'center',
      'z-index': '3000',
      'font-family': 'Inter, system-ui, Avenir, Helvetica, Arial, sans-serif',
      color: '#f8fafc'
    }}>
      <div style={{
        background: '#1e293b',
        padding: '40px',
        'border-radius': '16px',
        border: '1px solid #334155',
        'box-shadow': '0 25px 50px -12px rgba(0, 0, 0, 0.5)',
        'max-width': '400px',
        width: '100%',
        'text-align': 'center'
      }}>
        <h2 style={{ 'margin-top': 0, 'margin-bottom': '24px', 'font-size': '24px', color: '#fbbf24' }}>Create Character</h2>
        <p style={{ 'margin-bottom': '24px', color: '#94a3b8' }}>Your previous character has perished. Choose a new animal to return to the world.</p>
        
        <div style={{
          display: 'grid',
          'grid-template-columns': 'repeat(auto-fill, minmax(80px, 1fr))',
          gap: '12px',
          'margin-bottom': '32px',
          'max-height': '300px',
          'overflow-y': 'auto',
          padding: '8px'
        }}>
          <For each={AVAILABLE_MODELS}>
            {(model) => (
              <button
                onClick={() => setSelectedModel(model)}
                style={{
                  padding: '12px 8px',
                  background: selectedModel() === model ? '#fbbf24' : '#334155',
                  color: selectedModel() === model ? '#0f172a' : '#f8fafc',
                  border: 'none',
                  'border-radius': '8px',
                  cursor: 'pointer',
                  transition: 'all 0.2s',
                  'font-size': '11px',
                  'font-weight': '600'
                }}
              >
                {model.split('-')[1].replace('.glb', '').toUpperCase()}
              </button>
            )}
          </For>
        </div>

        <button
          onClick={handleSubmit}
          style={{
            width: '100%',
            padding: '14px',
            background: '#fbbf24',
            color: '#0f172a',
            border: 'none',
            'border-radius': '8px',
            'font-weight': '700',
            cursor: 'pointer',
            'font-size': '16px',
            transition: 'transform 0.1s'
          }}
          onMouseDown={(e) => (e.currentTarget.style.transform = 'scale(0.98)')}
          onMouseUp={(e) => (e.currentTarget.style.transform = 'scale(1)')}
        >
          Begin Journey
        </button>
      </div>
    </div>
  );
}
