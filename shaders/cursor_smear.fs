#version 330

// Rastro elástico do cursor (estilo Neovide / Ghostty) mantendo o texto 100% nítido.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;
uniform vec4 u_cursor;      // x, y, w, h em pixels (origem topo-esquerdo)
uniform vec4 u_prev_cursor; // posição anterior
uniform float u_cursor_time;

out vec4 finalColor;

// Distância assinada a uma cápsula entre pontos a e b com raio r
float sdCapsule(vec2 p, vec2 a, vec2 b, float r) {
    vec2 pa = p - a;
    vec2 ba = b - a;
    float denom = max(dot(ba, ba), 0.0001);
    float h = clamp(dot(pa, ba) / denom, 0.0, 1.0);
    return length(pa - ba * h) - r;
}

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec3 color = base.rgb;

    vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);
    float duration = 0.22;
    float dt = u_time - u_cursor_time;

    if (u_cursor.z > 0.0 && u_cursor.w > 0.0 && u_prev_cursor.z > 0.0 && dt >= 0.0 && dt < duration) {
        float progress = dt / duration;
        // Ease-out cúbico
        float ease = 1.0 - pow(1.0 - progress, 3.0);

        vec2 curCenter = u_cursor.xy + u_cursor.zw * 0.5;
        vec2 prevCenter = u_prev_cursor.xy + u_prev_cursor.zw * 0.5;
        vec2 tailCenter = mix(prevCenter, curCenter, ease);

        float distMoved = length(curCenter - tailCenter);
        if (distMoved > 1.0) {
            float radius = min(u_cursor.z, u_cursor.w) * 0.45 * (1.0 - progress * 0.45);
            float d = sdCapsule(px, tailCenter, curCenter, radius);

            vec2 seg = curCenter - tailCenter;
            float along = clamp(dot(px - tailCenter, seg) / max(dot(seg, seg), 0.001), 0.0, 1.0);
            float fade = (1.0 - progress) * mix(0.25, 1.0, along);

            float body = smoothstep(2.0, -1.0, d) * fade * 0.55;
            float softGlow = exp(-max(d, 0.0) * 0.16) * fade * 0.30;

            vec3 trailColor = vec3(0.32, 0.85, 0.56);
            color += trailColor * (body + softGlow);
        }
    }

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
