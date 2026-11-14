# Toggle

Chave liga e desliga para preferências que valem na hora, sem botão de salvar.

**Marcação:** `<label class="fp-check"><input type="checkbox" role="switch" class="fp-switch">Texto</label>`. Svelte: props `checked` (bind), `label`, `description` (texto abaixo, opcional), `disabled`.

- O rótulo descreve o estado ligado ("Mostrar previstos"), nunca uma pergunta.
- Use para filtros persistentes (previstos no registro) e configurações (sincronizar ao fechar, senha do livro).
- Se a mudança tem consequência que o usuário precisa entender, ponha a explicação logo abaixo. Exemplo: ao ligar a senha do livro, diga que ela só bloqueia a abertura pelo app e não criptografa o arquivo.
- Em formulários com Salvar, use Checkbox.
